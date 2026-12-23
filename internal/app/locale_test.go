package app

import (
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/razzie-cloud/planner/internal/config"
	"github.com/razzie-cloud/planner/internal/store"
	"github.com/razzie-cloud/planner/internal/web"
	"github.com/razzie-cloud/planner/tests/browser"
)

func TestLocalizedPagesAndErrors(t *testing.T) {
	storage := testStorage(t)
	owner := uuid.New()
	signer := newTestSigner(t, testOrigin)
	handler, err := New(config.Config{Origin: testOrigin}, storage, signer.verifier, nil)
	if err != nil {
		t.Fatal(err)
	}
	board, err := storage.CreateBoard(t.Context(), owner, uuid.NewString(), "Your boards", "simple")
	if err != nil {
		t.Fatal(err)
	}
	if board.BuiltinType != "simple" {
		t.Fatal("built-in copy lost its provenance")
	}
	// An identical custom name must stay user content, even when it is a catalog key.
	custom := store.Type{ID: uuid.NewString(), Name: "Simple", Description: "Your boards", Columns: []string{"Done"}}
	if err = storage.CreateType(t.Context(), owner, custom); err != nil {
		t.Fatal(err)
	}
	customBoard, err := storage.CreateBoard(t.Context(), owner, uuid.NewString(), "Custom", custom.ID)
	if err != nil || customBoard.BuiltinType != "" {
		t.Fatal(customBoard, err)
	}
	for _, accept := range []string{"hu-HU,en;q=0.5", "en-GB", "fr"} {
		language := web.SelectLanguage(accept)
		for _, path := range []string{"/boards", "/types", "/boards/" + board.ID} {
			for _, fragment := range []bool{false, true} {
				r := httptest.NewRequest("GET", testOrigin+path, nil)
				r.Header.Set("Accept-Language", accept)
				if fragment {
					r.Header.Set("HX-Request", "true")
				}
				signer.sign(r, testOrigin, owner)
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				if w.Code != 200 || w.Header().Get("Content-Language") != language.Tag() || !strings.Contains(w.Header().Get("Vary"), "Accept-Language") || w.Header().Get("Cache-Control") != "no-store" {
					t.Fatalf("%s: %d %v", path, w.Code, w.Header())
				}
				body := w.Body.String()
				reload := "Reload board"
				if path == "/boards" {
					reload = "Reload boards"
				}
				if !strings.Contains(body, language.T("Your workspace")) || !strings.Contains(body, language.T(reload)) {
					t.Fatal("missing localized shell")
				}
				if !fragment && !strings.Contains(body, `<html lang="`+language.Tag()+`">`) {
					t.Fatal("wrong document language")
				}
				if path == "/boards/"+board.ID && !strings.Contains(body, `id="board-heading">Your boards</h1>`) {
					t.Fatal("board name was translated")
				}
			}
		}
		r := httptest.NewRequest("POST", testOrigin+"/api/boards", nil)
		r.Header.Set("Accept-Language", accept)
		signer.sign(r, testOrigin, owner)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != 403 || !strings.Contains(w.Body.String(), language.T("Submit this change from Planner.")) {
			t.Fatal(w.Code, w.Body.String())
		}
		w = httptest.NewRecorder()
		(&Server{}).failure(w, r, store.ErrConflict)
		if w.Code != 409 || !strings.Contains(w.Body.String(), language.T("The saved board changed. Your draft is kept. Reload the board before applying this change.")) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestBrowserHungarianPlanner(t *testing.T) {
	if os.Getenv("CHROMIUM_EXECUTABLE_PATH") == "" {
		t.Skip("set CHROMIUM_EXECUTABLE_PATH")
	}
	storage := testStorage(t)
	owner := uuid.New()
	signer := newTestSigner(t, testOrigin)
	handler, err := New(config.Config{Origin: testOrigin}, storage, signer.verifier, nil)
	if err != nil {
		t.Fatal(err)
	}
	board, err := storage.CreateBoard(t.Context(), owner, uuid.NewString(), "Your boards", "simple")
	if err != nil {
		t.Fatal(err)
	}
	board, err = storage.Change(t.Context(), owner, board.ID, store.Change{Kind: "create_card", Revision: board.Revision, ID: uuid.NewString(), Title: `Done <draft>`, Description: "**Your boards**", Color: "Gold", ColumnID: board.ColumnIDs[0]})
	if err != nil {
		t.Fatal(err)
	}
	b := browser.Start(func(req browser.Request) browser.Response {
		if !strings.HasPrefix(req.URL, testOrigin+"/") {
			t.Errorf("external request %s", req.URL)
			return browser.Response{Status: 403}
		}
		r := httptest.NewRequest(req.Method, req.URL, strings.NewReader(req.PostData))
		for key, value := range req.Headers {
			r.Header.Set(key, value)
		}
		r.Header.Set("Accept-Language", "hu-HU,en;q=0.5")
		signer.sign(r, testOrigin, owner)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		headers := map[string]string{}
		for k, v := range w.Header() {
			if len(v) > 0 && k != "Content-Type" {
				headers[k] = v[0]
			}
		}
		return browser.Response{Status: w.Code, Type: w.Header().Get("Content-Type"), Body: w.Body.Bytes(), Headers: headers}
	})
	defer b.Close()
	b.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `window.cspErrors=[];addEventListener('securitypolicyviolation',e=>cspErrors.push(e.violatedDirective));`})
	for _, theme := range []string{"light", "dark"} {
		b.Call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": theme}}})
		for _, width := range []int{320, 390, 768, 1440} {
			b.Viewport(width, 1000)
			for _, path := range []string{"/boards", "/types", "/boards/" + board.ID} {
				b.Navigate(testOrigin + path)
				b.Run(`await wait(()=>document.body.dataset.ready==='true');assert(document.documentElement.lang==='hu','language');assert(document.documentElement.scrollWidth<=innerWidth,'overflow');assert(cspErrors.length===0,'CSP');assert(el('.service-name').textContent==='Tervező','service name');assert([...document.images].every(i=>i.complete&&i.naturalWidth),'images');`)
				if path == "/types" {
					b.Run(`assert(el('.type-card h2').textContent==='Egyszerű','built-in type');assert(el('.column-row input').value==='Teendők','new custom type defaults');el('[data-use-type]').click();assert(el('#board-create').open,'dialog');assert(el('#board-type option').textContent.includes('oszlop'),'column count');const box=el('#board-create article').getBoundingClientRect();assert(box.left>=0&&box.right<=innerWidth,'dialog fits');el('#board-create [data-close-board]').click();`)
				}
				if path == "/boards/"+board.ID {
					b.Run(`assert(el('#board-heading').textContent==='Your boards','user name preserved');assert(el('.column h2,.move-task span').textContent==='Teendők','builtin column');assert(el('.ticket-title').textContent==='Done <draft>','title escaped and preserved');assert(el('#board-total').textContent==='1 kártya','count');el('[data-color]').click();assert(el('[data-swatch="Gold"]').getAttribute('aria-label')==='Arany','color label');el('#color-picker').hidePopover();el('[data-edit]').click();assert(el('#card-dialog-title').textContent==='Kártya szerkesztése','editor');const box=el('#card-dialog article').getBoundingClientRect();assert(box.left>=0&&box.right<=innerWidth,'editor fits');const field=el('#card-title').getBoundingClientRect(),area=el('#card-description').getBoundingClientRect();assert(Math.abs(field.left-area.left)<2&&Math.abs(field.right-area.right)<2,'editor field edges aligned');const actions=[...document.querySelectorAll('#card-form .dialog-actions button')].map(e=>e.getBoundingClientRect());assert(Math.max(...actions.map(b=>b.height))-Math.min(...actions.map(b=>b.height))<2,'action heights aligned');`)
					if width == 390 || width == 1440 {
						saveLocaleScreenshot(t, b, "planner-editor-"+theme+"-"+strconv.Itoa(width))
					}
					b.Run(`el('#card-dialog [data-close]').click();el('[data-view=columns]').click();el('[data-pick-card]').click();assert(el('#placement-copy').textContent.includes('mozgatása'),'movement');el('#cancel-placement').click();`)
				}
			}
		}
	}
	b.Run(`window.header=el('.topbar');el('.sidebar a[href="/types"]').click();await wait(()=>!!document.querySelector('#type-form'));assert(el('.topbar')===header,'shell survives swap');assert(el('.type-card h2').textContent==='Egyszerű','translation after swap');el('[data-use-type]').click();el('#board-name').value='Hungarian board';el('#board-form').requestSubmit();await wait(()=>document.querySelector('#board-heading')?.textContent==='Hungarian board');assert(el('.column h2').textContent==='Teendők','new built-in board');el('[data-add]').click();el('#quick-title').value='Custom task';el('#quick-form').requestSubmit();await wait(()=>document.querySelectorAll('.ticket').length===1);assert(el('#feedback').textContent==='Kártya hozzáadva.','save status');el('[data-edit]').click();el('#card-title').value='Retained draft';el('#card-title').dispatchEvent(new Event('input',{bubbles:true}));window.confirm=message=>{window.confirmCopy=message;return false};el('.sidebar a[href="/types"]').click();await frame();assert(confirmCopy==='Elhagyod az oldalt, és elveted a mentetlen piszkozatot?','draft guard');assert(el('#card-title').value==='Retained draft','draft retained');`)
}

func saveLocaleScreenshot(t *testing.T, b *browser.Browser, name string) {
	t.Helper()
	dir := os.Getenv("LOCALIZATION_SCREENSHOT_DIR")
	if dir == "" {
		return
	}
	var shot struct{ Data string }
	if err := json.Unmarshal(b.Call("Page.captureScreenshot", map[string]any{"format": "png"}), &shot); err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, name+".png"), raw, 0644); err != nil {
		t.Fatal(err)
	}
}

func TestBuiltinCatalogCoverage(t *testing.T) {
	for _, language := range web.Supported() {
		if language == web.English {
			continue
		}
		var messages map[string]string
		if err := json.Unmarshal([]byte(language.BrowserMessages()), &messages); err != nil {
			t.Fatal(err)
		}
		sources := append([]string(nil), store.Colors...)
		for _, typ := range store.Defaults() {
			sources = append(sources, typ.Name, typ.Description)
			sources = append(sources, typ.Columns...)
		}
		for _, source := range sources {
			if messages[source] == "" {
				t.Errorf("%s is missing built-in text %q", language.Tag(), source)
			}
		}
	}
}
