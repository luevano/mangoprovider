package mangaplus

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/luevano/mangoplus"
	mango "github.com/luevano/mangoprovider"
	"google.golang.org/protobuf/proto"
)

// fakePlus: Transport answering like MangaPlus's app and web apis with mangoplus's recorded
// responses (no request leaves the test), counting the requests by api and secret.
type fakePlus struct {
	mu       sync.Mutex
	requests []string
}

const (
	paidSecret = "0123456789abcdef0123456789abcdef"
	freeSecret = "fedcba9876543210fedcba9876543210"
)

func (f *fakePlus) RoundTrip(r *http.Request) (*http.Response, error) {
	api := "app"
	if strings.HasPrefix(mangoplus.BaseWebAPI, "https://"+r.URL.Host) {
		api = "web"
	}
	switch r.URL.Query().Get("secret") {
	case paidSecret:
		api += "-paid"
	case freeSecret:
		api += "-free"
	}
	path := r.URL.Path[strings.LastIndex(r.URL.Path, "/api/")+len("/api/"):]
	f.mu.Lock()
	f.requests = append(f.requests, api+" "+path)
	f.mu.Unlock()

	var body []byte
	var err error
	switch {
	case path == mangoplus.RegisterPath:
		body, err = proto.Marshal(&mangoplus.Response{Success: &mangoplus.SuccessResult{RegistrationData: &mangoplus.RegistrationData{DeviceSecret: freeSecret}}})
	// a chapter only the subscription opens
	case path == mangoplus.PagePathApp && r.URL.Query().Get("chapter_id") == "1" && !strings.HasSuffix(api, "-paid"):
		body, err = proto.Marshal(&mangoplus.Response{Error: &mangoplus.ErrorResult{EnglishPopup: &mangoplus.Popup{Body: "Invalid user access(11301)"}}})
	default:
		file := map[string]string{
			"app " + mangoplus.MangaPath:       "title_detailV3.bin",
			"app " + mangoplus.PagePathApp:     "manga_viewer_v3.bin",
			"web " + mangoplus.MangaPath:       "web_title_detailV3.bin",
			"web " + mangoplus.PagePathApp:     "web_manga_viewer_v3.bin",
			"web " + mangoplus.AllMangaWebPath: "web_allV2.bin",
		}[strings.TrimSuffix(strings.TrimSuffix(api, "-paid"), "-free")+" "+path]
		if file == "" {
			return nil, &http.ProtocolError{ErrorString: "unexpected request " + r.URL.Path}
		}
		body, err = os.ReadFile("testdata/" + file)
	}
	if err != nil {
		return nil, err
	}
	w := httptest.NewRecorder()
	w.Write(body)
	resp := w.Result()
	resp.Request = r
	return resp, nil
}

func loadFakePlus(t *testing.T, api mangoplus.API, secret, free string) (*plus, *fakePlus, *[]string) {
	t.Helper()
	fake := &fakePlus{}
	var registered []string
	options := mango.DefaultOptions()
	options.HTTPClient = &http.Client{Transport: fake}
	options.MangaPlus.API = api
	options.MangaPlus.Secret, options.MangaPlus.FreeSecret = secret, free
	options.MangaPlus.OnRegister = func(secret string) { registered = append(registered, secret) }
	options.MangaPlus.RequestInterval = 0
	plusOptions := options.MangaPlus.Options
	plusOptions.HTTPClient = options.HTTPClient
	client, err := mangoplus.NewPlusClient(plusOptions)
	if err != nil {
		t.Fatal(err)
	}
	freeC, err := freeClient(client, plusOptions)
	if err != nil {
		t.Fatal(err)
	}
	return &plus{client: client, free: freeC, filter: options.Filter, options: options.MangaPlus}, fake, &registered
}

// with a subscription on the app api (auto picks it with a secret), the lookups go through
// the free device, registered and saved when there's none; the subscription only for a
// chapter the free one can't open
func TestLookupsAvoidSubscription(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name     string
		api      mangoplus.API
		free     string
		register bool
	}{
		{"free device", mangoplus.APIApp, freeSecret, false},
		{"no free device", mangoplus.APIApp, "", true},
		{"auto", mangoplus.APIAuto, "", true},
	} {
		p, fake, registered := loadFakePlus(t, tt.api, paidSecret, tt.free)
		if _, err := p.ChapterURLsByMangaID(ctx, mango.Store{}, "100310"); err != nil {
			t.Fatal(err)
		}
		if id, found, err := p.MangaIDByChapterURL(ctx, mango.Store{}, website+"viewer/1020497"); !found || id == "" || err != nil {
			t.Fatalf("%s: MangaIDByChapterURL = %q, %v, %v", tt.name, id, found, err)
		}
		if id, found, err := p.MangaIDByChapterURL(ctx, mango.Store{}, website+"viewer/1"); !found || id == "" || err != nil {
			t.Fatalf("%s: subscription chapter = %q, %v, %v", tt.name, id, found, err)
		}
		want := []string{"app-free title_detailV3", "app-free manga_viewer_v3", "app-free manga_viewer_v3", "app-paid manga_viewer_v3"}
		if tt.register {
			want = slices.Insert(want, 0, "app register")
		}
		if !slices.Equal(fake.requests, want) {
			t.Errorf("%s: requests %v, want %v", tt.name, fake.requests, want)
		}
		if tt.register != slices.Equal(*registered, []string{freeSecret}) {
			t.Errorf("%s: saved %v", tt.name, *registered)
		}
	}

	// without a subscription the configured client is the free one
	p, fake, _ := loadFakePlus(t, mangoplus.APIApp, "", freeSecret)
	if p.free != p.client {
		t.Error("a second client without a subscription")
	}
	if _, _, err := p.MangaIDByChapterURL(ctx, mango.Store{}, website+"viewer/1020497"); err != nil || fake.requests[0] != "app-free manga_viewer_v3" {
		t.Errorf("free: %v, %v", fake.requests, err)
	}

	// the web api, secrets or not
	p, fake, _ = loadFakePlus(t, mangoplus.APIWeb, paidSecret, freeSecret)
	if _, err := p.ChapterURLsByMangaID(ctx, mango.Store{}, "100020"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.MangaIDByChapterURL(ctx, mango.Store{}, website+"viewer/1020497"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"web title_detailV3", "web manga_viewer_v3"}; !slices.Equal(fake.requests, want) {
		t.Errorf("web: requests %v, want %v", fake.requests, want)
	}
}

// the app api lists every chapter in chapter_list_v2 (GHOST FIXERS: 129), the web api in
// chapter_list_group's first, mid and last lists (the recording is trimmed to 8 of One Piece)
func TestMangaChapterURLs(t *testing.T) {
	ctx := context.Background()
	p, _, _ := loadFakePlus(t, mangoplus.APIApp, paidSecret, freeSecret)
	urls, err := p.ChapterURLsByMangaID(ctx, mango.Store{}, "100310")
	if err != nil || len(urls) != 129 || urls[0] != website+"viewer/1020497" {
		t.Errorf("app: %d urls, %v", len(urls), err)
	}

	p, _, _ = loadFakePlus(t, mangoplus.APIWeb, paidSecret, "")
	urls, err = p.ChapterURLsByMangaID(ctx, mango.Store{}, "100020")
	want := []string{"1000486", "1000487", "1000488", "1000489", "1030379", "1030380", "1030381", "1030615"}
	if err != nil || len(urls) != len(want) {
		t.Fatalf("web: %v, %v", urls, err)
	}
	for _, id := range want {
		if !slices.Contains(urls, website+"viewer/"+id) {
			t.Errorf("web: no chapter %s in %v", id, urls)
		}
	}
}

func TestMangaIDsByTitle(t *testing.T) {
	p, fake, _ := loadFakePlus(t, mangoplus.APIWeb, paidSecret, "")
	store := mango.NewMemoryStore()
	for range 2 {
		ids, err := p.MangaIDsByTitle(context.Background(), store, "apple to orange")
		if err != nil || len(ids) == 0 || ids[0] != "100237" {
			t.Fatalf("ids %v, %v", ids, err)
		}
	}
	if !slices.Equal(fake.requests, []string{"web title_list/allV2"}) {
		t.Errorf("requests %v, want one list of the titles", fake.requests)
	}
}
