package mangoprovider

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/logger"
	"github.com/luevano/libmangal/mangadata"
)

var (
	_ libmangal.Provider          = (*Provider)(nil)
	_ libmangal.AccountProvider   = (*Provider)(nil)
	_ libmangal.MangaByIDProvider = (*Provider)(nil)

	_ libmangal.MangaIDByChapterURLProvider   = (*Provider)(nil)
	_ libmangal.MangaIDsByChapterURLsProvider = (*Provider)(nil)
	_ libmangal.ChapterURLsByMangaIDProvider  = (*Provider)(nil)
	_ libmangal.MangaIDsByTitleProvider       = (*Provider)(nil)
	_ libmangal.MangaCoversProvider           = (*Provider)(nil)
	_ libmangal.MangaVolumeListProvider       = (*Provider)(nil)
	_ libmangal.ChapterLanguagesProvider      = (*Provider)(nil)
)

type Functions struct {
	SearchMangas   func(context.Context, Store, string) ([]mangadata.Manga, error)
	MangaVolumes   func(context.Context, Store, Manga) ([]mangadata.Volume, error)
	VolumeChapters func(context.Context, Store, Volume) ([]mangadata.Chapter, error)
	ChapterPages   func(context.Context, Store, Chapter) ([]mangadata.Page, error)
	GetPageImage   func(context.Context, *http.Client, Page) ([]byte, error)
	// MangaByID: Optional, the manga with the given id, found false if there's none.
	MangaByID func(context.Context, Store, string) (mangadata.Manga, bool, error)
	// MangaIDByChapterURL: Optional, the id of the manga of the chapter at the URL, found false
	// if there's no such chapter.
	MangaIDByChapterURL func(context.Context, Store, string) (string, bool, error)
	// MangaIDsByChapterURLs: Optional, the manga id of each chapter at the URLs the site has, in
	// a few requests (see libmangal.MangaIDsByChapterURLsProvider).
	MangaIDsByChapterURLs func(context.Context, Store, []string) (map[string]string, error)
	// ChapterURLsByMangaID: Optional, the URL of every chapter the site has for the manga with
	// the given id, unfiltered (see libmangal.ChapterURLsByMangaIDProvider).
	ChapterURLsByMangaID func(context.Context, Store, string) ([]string, error)
	// MangaIDsByTitle: Optional, the ids of the site's mangas whose title matches, closest
	// first, a few at most (see libmangal.MangaIDsByTitleProvider).
	MangaIDsByTitle func(context.Context, Store, string) ([]string, error)
	// MangaCovers: Optional, every cover the site has for the manga with the given id, by
	// volume (see libmangal.MangaCoversProvider, and set its ProviderTraits.Covers).
	MangaCovers func(context.Context, Store, string) ([]libmangal.MangaCover, error)
	// MangaVolumeList: Optional, which volume each chapter of the manga with the given id is
	// in (see libmangal.MangaVolumeListProvider).
	MangaVolumeList func(context.Context, Store, string) ([]libmangal.MangaVolume, error)
	// ChapterLanguages: Optional, the languages the chapters with the given numbers are in
	// (see libmangal.ChapterLanguagesProvider).
	ChapterLanguages func(context.Context, string, []float32) ([]libmangal.ChapterLanguages, error)
	// Close: Optional, frees what the provider holds (e.g. a headless browser).
	Close func() error
	// Account: Optional, the user's account (e.g. a subscription).
	Account func(context.Context) (libmangal.Account, bool, error)
}

type Provider struct {
	libmangal.ProviderInfo
	Options Options
	F       Functions

	client *http.Client
	store  Store
	log    *Logger
}

func (p *Provider) String() string {
	return p.Name
}

func (p *Provider) Close() error {
	var err error
	if p.F.Close != nil {
		err = p.F.Close()
	}
	return errors.Join(err, p.store.Close())
}

// Account: The user's account, found false if the provider has none.
func (p *Provider) Account(ctx context.Context) (libmangal.Account, bool, error) {
	if p.F.Account == nil {
		return libmangal.Account{}, false, nil
	}
	account, found, err := p.F.Account(ctx)
	if err != nil {
		return account, found, fmt.Errorf("%s: account: %w", p.ProviderInfo.ID, shared(err))
	}
	return account, found, nil
}

func (p *Provider) Info() libmangal.ProviderInfo {
	return p.ProviderInfo
}

func (p *Provider) SetLogger(logger *logger.Logger) {
	p.log.SetLogger(logger)
}

func (p *Provider) SearchMangas(
	ctx context.Context,
	query string,
) ([]mangadata.Manga, error) {
	p.log.Log("searching mangas with query %q", query)

	var mangas []mangadata.Manga
	err := p.retryBadResponse(ctx, func() (err error) {
		mangas, err = p.F.SearchMangas(ctx, p.store.forContext(ctx), query)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("%s: search %q: %w", p.ProviderInfo.ID, query, shared(err))
	}
	for _, manga := range mangas {
		p.fill(manga)
	}
	return mangas, nil
}

// MangaByID: The manga with the given id, found false if there's none. The error matches
// libmangal.ErrMangaByIDUnsupported if the provider can't get mangas by id.
func (p *Provider) MangaByID(ctx context.Context, id string) (mangadata.Manga, bool, error) {
	if p.F.MangaByID == nil {
		return nil, false, fmt.Errorf("%s: %w", p.ProviderInfo.ID, libmangal.ErrMangaByIDUnsupported)
	}
	p.log.Log("getting manga with id %q", id)
	var manga mangadata.Manga
	var found bool
	err := p.retryBadResponse(ctx, func() (err error) {
		manga, found, err = p.F.MangaByID(ctx, p.store.forContext(ctx), id)
		return err
	})
	if err != nil {
		return nil, false, fmt.Errorf("%s: manga %q: %w", p.ProviderInfo.ID, id, shared(err))
	}
	if !found || manga == nil {
		return nil, false, nil
	}
	p.fill(manga)
	return manga, true, nil
}

// MangaIDByChapterURL: The id of the manga the chapter at the URL belongs to, found false if
// there's no such chapter. The error matches libmangal.ErrMangaIDByChapterURLUnsupported if
// the provider can't tell.
func (p *Provider) MangaIDByChapterURL(ctx context.Context, chapterURL string) (string, bool, error) {
	if p.F.MangaIDByChapterURL == nil {
		return "", false, fmt.Errorf("%s: %w", p.ProviderInfo.ID, libmangal.ErrMangaIDByChapterURLUnsupported)
	}
	p.log.Log("getting the manga id of chapter %q", chapterURL)
	var id string
	var found bool
	err := p.retryBadResponse(ctx, func() (err error) {
		id, found, err = p.F.MangaIDByChapterURL(ctx, p.store.forContext(ctx), chapterURL)
		return err
	})
	if err != nil {
		return "", false, fmt.Errorf("%s: manga id of chapter %q: %w", p.ProviderInfo.ID, chapterURL, shared(err))
	}
	return id, found, nil
}

// MangaIDsByChapterURLs: The manga id of each chapter at the URLs the site has, by URL. The
// error matches libmangal.ErrMangaIDsByChapterURLsUnsupported if the provider can't tell them
// in a few requests.
func (p *Provider) MangaIDsByChapterURLs(ctx context.Context, chapterURLs []string) (map[string]string, error) {
	if p.F.MangaIDsByChapterURLs == nil {
		return nil, fmt.Errorf("%s: %w", p.ProviderInfo.ID, libmangal.ErrMangaIDsByChapterURLsUnsupported)
	}
	p.log.Log("getting the manga ids of %d chapters", len(chapterURLs))
	var ids map[string]string
	err := p.retryBadResponse(ctx, func() (err error) {
		ids, err = p.F.MangaIDsByChapterURLs(ctx, p.store.forContext(ctx), chapterURLs)
		return err
	})
	if err != nil {
		return ids, fmt.Errorf("%s: manga ids of %d chapters: %w", p.ProviderInfo.ID, len(chapterURLs), shared(err))
	}
	return ids, nil
}

// ChapterURLsByMangaID: The URL of every chapter the site has for the manga with the given id,
// unfiltered. The error matches libmangal.ErrChapterURLsByMangaIDUnsupported if the provider
// can't list them.
func (p *Provider) ChapterURLsByMangaID(ctx context.Context, mangaID string) ([]string, error) {
	if p.F.ChapterURLsByMangaID == nil {
		return nil, fmt.Errorf("%s: %w", p.ProviderInfo.ID, libmangal.ErrChapterURLsByMangaIDUnsupported)
	}
	p.log.Log("getting the chapter urls of manga %q", mangaID)
	var urls []string
	err := p.retryBadResponse(ctx, func() (err error) {
		urls, err = p.F.ChapterURLsByMangaID(ctx, p.store.forContext(ctx), mangaID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("%s: chapter urls of manga %q: %w", p.ProviderInfo.ID, mangaID, shared(err))
	}
	return urls, nil
}

// MangaCovers: Every cover the site has for the manga with the given id, by volume. The error
// matches libmangal.ErrMangaCoversUnsupported if the provider can't list them.
func (p *Provider) MangaCovers(ctx context.Context, mangaID string) ([]libmangal.MangaCover, error) {
	if p.F.MangaCovers == nil {
		return nil, fmt.Errorf("%s: %w", p.ProviderInfo.ID, libmangal.ErrMangaCoversUnsupported)
	}
	p.log.Log("getting the covers of manga %q", mangaID)
	var covers []libmangal.MangaCover
	err := p.retryBadResponse(ctx, func() (err error) {
		covers, err = p.F.MangaCovers(ctx, p.store.forContext(ctx), mangaID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("%s: covers of manga %q: %w", p.ProviderInfo.ID, mangaID, shared(err))
	}
	return covers, nil
}

// MangaVolumeList: Which volume each chapter of the manga with the given id is in. The error
// matches libmangal.ErrMangaVolumeListUnsupported if the provider can't tell.
func (p *Provider) MangaVolumeList(ctx context.Context, mangaID string) ([]libmangal.MangaVolume, error) {
	if p.F.MangaVolumeList == nil {
		return nil, fmt.Errorf("%s: %w", p.ProviderInfo.ID, libmangal.ErrMangaVolumeListUnsupported)
	}
	p.log.Log("getting the volume list of manga %q", mangaID)
	var volumes []libmangal.MangaVolume
	err := p.retryBadResponse(ctx, func() (err error) {
		volumes, err = p.F.MangaVolumeList(ctx, p.store.forContext(ctx), mangaID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("%s: volume list of manga %q: %w", p.ProviderInfo.ID, mangaID, shared(err))
	}
	return volumes, nil
}

// ChapterLanguages: The languages the chapters with the given numbers are in. The error
// matches libmangal.ErrChapterLanguagesUnsupported if the provider can't tell.
func (p *Provider) ChapterLanguages(ctx context.Context, mangaID string, numbers []float32) ([]libmangal.ChapterLanguages, error) {
	if p.F.ChapterLanguages == nil {
		return nil, fmt.Errorf("%s: %w", p.ProviderInfo.ID, libmangal.ErrChapterLanguagesUnsupported)
	}
	p.log.Log("getting the languages of %d chapters of manga %q", len(numbers), mangaID)
	var languages []libmangal.ChapterLanguages
	err := p.retryBadResponse(ctx, func() (err error) {
		languages, err = p.F.ChapterLanguages(ctx, mangaID, numbers)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("%s: chapter languages of manga %q: %w", p.ProviderInfo.ID, mangaID, shared(err))
	}
	return languages, nil
}

// MangaIDsByTitle: The ids of the site's mangas whose title matches, closest first, a few
// at most. The error matches libmangal.ErrMangaIDsByTitleUnsupported if the provider can't
// tell.
func (p *Provider) MangaIDsByTitle(ctx context.Context, title string) ([]string, error) {
	if p.F.MangaIDsByTitle == nil {
		return nil, fmt.Errorf("%s: %w", p.ProviderInfo.ID, libmangal.ErrMangaIDsByTitleUnsupported)
	}
	p.log.Log("getting the manga ids of title %q", title)
	var ids []string
	err := p.retryBadResponse(ctx, func() (err error) {
		ids, err = p.F.MangaIDsByTitle(ctx, p.store.forContext(ctx), title)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("%s: manga ids of title %q: %w", p.ProviderInfo.ID, title, shared(err))
	}
	return ids, nil
}

func (p *Provider) MangaVolumes(
	ctx context.Context,
	manga mangadata.Manga,
) ([]mangadata.Volume, error) {
	m, ok := manga.(*Manga)
	if !ok {
		return nil, fmt.Errorf("expected a mangoprovider manga, got %T", manga)
	}

	p.log.Log("fetching volumes for manga %q", m)
	var volumes []mangadata.Volume
	err := p.retryBadResponse(ctx, func() (err error) {
		volumes, err = p.F.MangaVolumes(ctx, p.store.forContext(ctx), *m)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("%s: volumes of %q: %w", p.ProviderInfo.ID, m, shared(err))
	}
	// the metadata may be read with the volumes (the scrapers)
	p.fill(m)
	return volumes, nil
}

// fill: The metadata fields every site shares, from the manga, where the site's package left
// them empty: done here once for every manga a provider returns. Metadata without a title
// (a scraper's search result) or set by the caller (e.g. AniList's) is left as is.
func (p *Provider) fill(manga mangadata.Manga) {
	m, ok := manga.(*Manga)
	if !ok || m.Metadata_ == nil {
		return
	}
	code := SiteCode(p.ProviderInfo.ID)
	meta, ok := (*m.Metadata_).(*mangadata.Metadata)
	if !ok || meta.Title() == "" || (meta.ProviderIDCode != "" && meta.ProviderIDCode != code) {
		return
	}
	meta.ProviderID = cmp.Or(meta.ProviderID, m.ID)
	meta.ProviderIDCode = code
	meta.SourceURL = cmp.Or(meta.SourceURL, m.URL)
	meta.CoverImage = cmp.Or(meta.CoverImage, m.Cover)
}

func (p *Provider) VolumeChapters(
	ctx context.Context,
	volume mangadata.Volume,
) ([]mangadata.Chapter, error) {
	v, ok := volume.(*Volume)
	if !ok {
		return nil, fmt.Errorf("expected a mangoprovider volume, got %T", volume)
	}

	p.log.Log("fetching chapters for volume %s", v.String())
	var chapters []mangadata.Chapter
	err := p.retryBadResponse(ctx, func() (err error) {
		chapters, err = p.F.VolumeChapters(ctx, p.store.forContext(ctx), *v)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("%s: chapters of %q vol %s: %w", p.ProviderInfo.ID, v.Manga_, v, shared(err))
	}
	// the pages are got by the id, the site sent a chapter without one
	return slices.DeleteFunc(slices.Clone(chapters), func(c mangadata.Chapter) bool {
		if ch, ok := c.(*Chapter); ok && ch.ID == "" {
			p.log.Log("skipping chapter %q (%s): no id", ch, ch.URL)
			return true
		}
		return false
	}), nil
}

func (p *Provider) ChapterPages(
	ctx context.Context,
	chapter mangadata.Chapter,
) ([]mangadata.Page, error) {
	c, ok := chapter.(*Chapter)
	if !ok {
		return nil, fmt.Errorf("expected a mangoprovider chapter, got %T", chapter)
	}

	p.log.Log("fetching pages for chapter %q", c)
	var pages []mangadata.Page
	err := p.retryBadResponse(ctx, func() (err error) {
		pages, err = p.F.ChapterPages(ctx, p.store.forContext(ctx), *c)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("%s: pages of chapter %q: %w", p.ProviderInfo.ID, c, shared(err))
	}
	return pages, nil
}

func (p *Provider) GetPageImage(
	ctx context.Context,
	page mangadata.Page,
) ([]byte, error) {
	page_, ok := page.(*Page)
	if !ok {
		return nil, fmt.Errorf("expected a mangoprovider page, got %T", page)
	}

	getPageImage := GenericGetPageImage
	if p.F.GetPageImage != nil {
		getPageImage = p.F.GetPageImage
	}
	ctx = context.WithValue(ctx, pageRetryKey{}, func(retry int, wait time.Duration) {
		p.log.Status(ctx, "page of chapter %q: 429 too many requests, retry %d/%d in %s", page_.Chapter_, retry, pageRetries, wait.Round(time.Second))
	})
	image, err := getPageImage(ctx, p.client, *page_)
	if err != nil {
		return nil, fmt.Errorf("%s: image for chapter %q: %w", p.ProviderInfo.ID, page_.Chapter_, shared(err))
	}
	return image, nil
}

// pageRetries is how many times a page is tried again after a 429, waiting Retry-After
// (at most maxRetryWait) or pageRetryWait, doubled each time.
const (
	pageRetries  = libmangal.DefaultPageRetries
	maxRetryWait = libmangal.DefaultMaxPageRetryWait
)

var pageRetryWait = libmangal.DefaultPageRetryWait

// pageRetryKey: the context value (a func(retry int, wait time.Duration)) that
// (*Provider).GetPageImage sets to report the retries of GenericGetPageImage.
type pageRetryKey struct{}

// GenericGetPageImage gets the page with libmangal.FetchPageImage, capped at 100 MiB.
func GenericGetPageImage(
	ctx context.Context,
	client *http.Client,
	page Page,
) ([]byte, error) {
	return GenericGetPageImageWith(ctx, client, page, libmangal.FetchPageImageOptions{})
}

// GenericGetPageImageWith is GenericGetPageImage with options, e.g. FailureRetries -1 for a
// provider with another server to try; the fields left zero take GenericGetPageImage's.
func GenericGetPageImageWith(
	ctx context.Context,
	client *http.Client,
	page Page,
	options libmangal.FetchPageImageOptions,
) ([]byte, error) {
	report, _ := ctx.Value(pageRetryKey{}).(func(int, time.Duration))
	options.Retries = cmp.Or(options.Retries, pageRetries)
	options.RetryWait = cmp.Or(options.RetryWait, pageRetryWait)
	options.MaxRetryWait = cmp.Or(options.MaxRetryWait, maxRetryWait)
	options.MaxSize = cmp.Or(options.MaxSize, maxBodySize)
	if options.OnRetry == nil {
		options.OnRetry = report
	}
	return libmangal.FetchPageImage(ctx, client, libmangal.PageImageRequest{
		URL:     page.URL,
		Headers: page.Headers,
		Cookies: page.Cookies,
	}, options)
}

// badResponseWaits: before each retry of an ErrBadResponse, the site's hiccups last a while
var badResponseWaits = []time.Duration{30 * time.Second, 45 * time.Second, time.Minute, time.Minute}

// retryBadResponse: f tried again after each of badResponseWaits while it fails with
// ErrBadResponse, each wait a status on the log; the last error says how many retries it took.
func (p *Provider) retryBadResponse(ctx context.Context, f func() error) error {
	err := f()
	for i, wait := range badResponseWaits {
		if !errors.Is(err, ErrBadResponse) {
			if err == nil && i > 0 {
				p.log.Log("got it after %d retries", i)
			}
			return err
		}
		p.log.Status(ctx, "%s, retry %d/%d in %s", err, i+1, len(badResponseWaits), wait)
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("%w (retried %d times)", err, i)
		case <-timer.C:
		}
		err = f()
	}
	if errors.Is(err, ErrBadResponse) {
		return fmt.Errorf("%w (retried %d times)", err, len(badResponseWaits))
	}
	return err
}
