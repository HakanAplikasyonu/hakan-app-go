package agenttasks

// Desktop helper screen maps (luca-ajan-sozlesme.md, "Ekran haritası
// sunucudan"). The desktop helper ships its maps (luca, sgk) embedded in
// the binary; a changed Luca or SGK screen used to need a desktop release.
// The server now keeps a versioned copy here (helpermaps/<site>.json,
// embedded in the server binary, so a map change is a server deploy). The
// helper asks for it at start and every 30 minutes and uses it only when
// it is valid, its revision is newer than the embedded one and its allowed
// hosts stay inside the embedded list. A site without a file answers 404:
// the helper keeps its embedded map.
//
// A map may declare "schema" (empty = 1). The helper sends the highest
// schema it understands (?schema=N, missing = 1); a map with a higher schema
// answers 404 so an older helper keeps its embedded map instead of running
// selectors it cannot read.
//
// The map travels as a string (content) with its SHA-256 so the helper
// checks the exact bytes it parses.

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

//go:embed helpermaps/*.json
var helperMapFiles embed.FS

// HelperMapMaxBytes is the largest map the server hands out.
const HelperMapMaxBytes = 512 << 10

// Helper map sites (the same names as the screen report sites).
var helperMapSites = map[string]bool{ScreenSiteLuca: true, ScreenSiteSGK: true}

// ErrHelperMapNotFound: the server has no map for the site.
var ErrHelperMapNotFound = errors.New("helper map not found")

// HelperMap is one versioned desktop helper map.
type HelperMap struct {
	Site     string `json:"site"`
	Revision int    `json:"revision"`
	Version  string `json:"version"`
	SHA256   string `json:"sha256"`
	Content  string `json:"content"`
	// Schema is the map's schema (1 when the file has none); not sent.
	Schema int `json:"-"`
}

// LoadHelperMap reads the site's map from the embedded files and checks its
// header (name = site, revision > 0, version set).
func LoadHelperMap(site string) (HelperMap, error) {
	return loadHelperMap(helperMapFiles, site)
}

func loadHelperMap(fsys fs.FS, site string) (HelperMap, error) {
	if !helperMapSites[site] {
		return HelperMap{}, ErrHelperMapNotFound
	}
	data, err := fs.ReadFile(fsys, "helpermaps/"+site+".json")
	if errors.Is(err, fs.ErrNotExist) {
		return HelperMap{}, ErrHelperMapNotFound
	}
	if err != nil {
		return HelperMap{}, err
	}
	if len(data) > HelperMapMaxBytes {
		return HelperMap{}, fmt.Errorf("helper map %s: %d bytes is too large", site, len(data))
	}
	var head struct {
		Name     string `json:"name"`
		Version  string `json:"version"`
		Revision int    `json:"revision"`
		Schema   int    `json:"schema"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&head); err != nil {
		return HelperMap{}, fmt.Errorf("helper map %s: %w", site, err)
	}
	if head.Name != site || head.Revision <= 0 || strings.TrimSpace(head.Version) == "" {
		return HelperMap{}, fmt.Errorf("helper map %s: name, version or revision is wrong", site)
	}
	if head.Schema <= 0 {
		head.Schema = 1
	}
	sum := sha256.Sum256(data)
	return HelperMap{
		Site: site, Revision: head.Revision, Version: head.Version,
		SHA256: hex.EncodeToString(sum[:]), Content: string(data), Schema: head.Schema,
	}, nil
}

// helperSchema is the map schema the helper says it understands (?schema=N);
// a missing or malformed value means 1 (helpers before beta.11).
func helperSchema(r *http.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("schema"))
	if err != nil || n <= 0 {
		return 1
	}
	return n
}

// getHelperMap: GET /v1/tenant/desktop-helper-maps/{site}.
func (h *Handler) getHelperMap(w http.ResponseWriter, r *http.Request) {
	m, err := LoadHelperMap(r.PathValue("site"))
	if err == nil && m.Schema > helperSchema(r) {
		err = ErrHelperMapNotFound
	}
	if errors.Is(err, ErrHelperMapNotFound) {
		response.NotFound(w, r, "the server has no screen map for this site; the helper keeps its embedded map")
		return
	}
	if err != nil {
		response.InternalErr(w, r, err, "the screen map could not be read")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, r, http.StatusOK, m)
}
