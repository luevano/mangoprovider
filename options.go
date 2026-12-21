package mangoprovider

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/netutil"
	"github.com/luevano/mangodex"
	"github.com/luevano/mangoplus"
	"github.com/luevano/mangoplus/creators"
	"github.com/philippgille/gokv"
	"github.com/philippgille/gokv/encoding"
	"github.com/philippgille/gokv/syncmap"
)

const BundleID = "mango"

// SiteCode is a provider's code in its own metadata's ids and its folders' tags
// (metadata.ID.Tag): its id without the bundle's prefix, "mangaplus" for "mango-mangaplus".
func SiteCode(providerID string) string {
	return strings.TrimPrefix(providerID, BundleID+"-")
}

const defaultUserAgent = netutil.BrowserUserAgent

// FilterOptions are general filtering options for all sources.
type FilterOptions = libmangal.FilterOptions

// DefaultFilterOptions filter nothing, see libmangal.DefaultFilterOptions.
func DefaultFilterOptions() FilterOptions {
	return libmangal.DefaultFilterOptions()
}

// HeadlessOptions are options that applied to the Headless browser,
// that some sources use for scraping.
type HeadlessOptions struct {
	// UseFlaresolverr if Flaresolverr should be used for the request.
	UseFlaresolverr bool

	// FlaresolverrURL the URL of the Flaresolverr API.
	FlaresolverrURL string

	// FlaresolverrClient: Optional, the client FlareSolverr's API is called with (not
	// guarded, it's on the user's network), a new one by default. No timeout shorter than
	// the solves, each request has its own.
	FlaresolverrClient *http.Client

	// Guard: Optional, called with a request's context before the headless browser loads a
	// page for it; an error refuses the request (e.g. a caller's cache-only reads).
	Guard func(ctx context.Context) error
}

func DefaultHeadlessOptions() HeadlessOptions {
	return HeadlessOptions{
		UseFlaresolverr: false,
		FlaresolverrURL: "http://localhost:8191/v1",
	}
}

// MangaDexOptions are options that apply to the MangaDex source.
type MangaDexOptions struct {
	// Options from the mangodex API package.
	mangodex.Options

	// DataSaver if lower quality images should be requested.
	DataSaver bool

	// ExcludeGroups: Scanlation groups (names, case insensitive, or ids) whose chapters are
	// left out.
	ExcludeGroups []string

	// PreferGroups: Scanlation groups (names, case insensitive, or ids) in order of
	// preference, for the one chapter per number of FilterOptions.AvoidDuplicateChapters. A
	// number without any of them gets the group with the most uploads in the volume.
	PreferGroups []string
}

func DefaultMangaDexOptions() MangaDexOptions {
	o := mangodex.DefaultOptions()
	return MangaDexOptions{
		Options:   o,
		DataSaver: false,
	}
}

// MangaPlusOptions are options that apply to the MangaPlus source.
type MangaPlusOptions struct {
	// Options from the mangoplus API package.
	mangoplus.Options

	// Quality of the images that should be requested.
	Quality string
}

func DefaultMangaPlusOptions() MangaPlusOptions {
	o := mangoplus.DefaultOptions()
	return MangaPlusOptions{
		Options: o,
		Quality: "super_high",
	}
}

// MangaPlusCreatorsOptions are options that apply to the MangaPlusCreators source.
type MangaPlusCreatorsOptions struct {
	// Options from the mangoplus API package.
	creators.Options
}

func DefaultMangaPlusCreatorsOptions() MangaPlusCreatorsOptions {
	o := creators.DefaultOptions()
	return MangaPlusCreatorsOptions{
		Options: o,
	}
}

// Options are the general mangoprovider options.
type Options struct {
	// HTTPClient HTTP client to use for all requests. It's used as is: keeping a site's urls
	// off private addresses is the app's job (mangal guards it).
	HTTPClient *http.Client

	// UserAgent to use for all HTTP requests.
	UserAgent string

	// CacheStore opens the provider's cache stores, one per libmangal.CacheKind it keeps.
	CacheStore libmangal.CacheStoreFunc

	// Parallelism: How many html requests the scrapers make at once, at most 4.
	Parallelism uint8

	// Filter options.
	Filter FilterOptions

	// Headless options.
	Headless HeadlessOptions

	// Mirrors: the preferred website (its Website or one of its Mirrors) by provider id.
	Mirrors map[string]string

	// MangaDex options
	MangaDex MangaDexOptions

	// MangaPlus options.
	MangaPlus MangaPlusOptions

	// MangaPlusCreators options.
	MangaPlusCreators MangaPlusCreatorsOptions

	// Settings: Optional, the values of the providers' declared settings
	// (libmangal.ProviderInfo.Settings), asked when a provider loads. When set, they
	// replace the matching MangaDex and MangaPlus fields; nil keeps those fields as they are.
	Settings libmangal.SettingsFunc

	// Debug: Optional, logs what answers without a request through HTTPClient: cache hits and
	// headless browser page loads (e.g. the app's --debug request log).
	Debug func(format string, a ...any)
}

func DefaultOptions() Options {
	return Options{
		HTTPClient: &http.Client{Timeout: time.Minute},
		UserAgent:  defaultUserAgent,
		CacheStore: func(dbName, bucketName string) (gokv.Store, error) {
			return syncmap.NewStore(syncmap.Options{Codec: encoding.Gob}), nil
		},
		Parallelism:       uint8(4),
		Filter:            DefaultFilterOptions(),
		Headless:          DefaultHeadlessOptions(),
		MangaDex:          DefaultMangaDexOptions(),
		MangaPlus:         DefaultMangaPlusOptions(),
		MangaPlusCreators: DefaultMangaPlusCreatorsOptions(),
	}
}
