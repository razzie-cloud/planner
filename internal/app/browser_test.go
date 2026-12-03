package app

import (
	"encoding/base64"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/razzie-cloud/planner/internal/config"
	"github.com/razzie-cloud/planner/internal/store"
	"github.com/razzie-cloud/planner/tests/browser"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestBrowserPlanner(t *testing.T) {
	if os.Getenv("CHROMIUM_EXECUTABLE_PATH") == "" {
		t.Skip("set CHROMIUM_EXECUTABLE_PATH")
	}
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			s := testStorage(t)
			owner := uuid.New()
			signer := newTestSigner(t, testOrigin)
			handler, e := New(config.Config{Origin: testOrigin, LandingOrigin: "https://home.example"}, s, signer.verifier, nil)
			if e != nil {
				t.Fatal(e)
			}
			initial, e := s.CreateBoard(t.Context(), owner, uuid.NewString(), "Home projects", "kanban")
			if e != nil {
				t.Fatal(e)
			}
			for _, title := range []string{"A reading corner", "Try a herb garden", "Pick photos"} {
				initial, e = s.Change(t.Context(), owner, initial.ID, store.Change{Kind: "create_card", Revision: initial.Revision, ID: uuid.NewString(), Title: title, Description: "**The details** worth keeping.", Color: "Gold", ColumnID: initial.ColumnIDs[0]})
				if e != nil {
					t.Fatal(e)
				}
			}
			var fail atomic.Bool
			b := browser.Start(func(req browser.Request) browser.Response {
				if !strings.HasPrefix(req.URL, testOrigin+"/") {
					t.Errorf("unexpected external request %s", req.URL)
					return browser.Response{Status: 403}
				}
				if fail.Load() && req.Method == "POST" {
					return browser.Response{Status: 503, Type: "application/json", Body: []byte(`{"error":"Save is unavailable. Your draft is kept; try again."}`)}
				}
				r := httptest.NewRequest(req.Method, req.URL, strings.NewReader(req.PostData))
				for k, v := range req.Headers {
					r.Header.Set(k, v)
				}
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
			b.Call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": theme}}})
			b.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `window.cspErrors=[];addEventListener('securitypolicyviolation',e=>cspErrors.push(e.violatedDirective));`})
			for _, width := range []int{320, 390, 768, 1440} {
				b.Viewport(width, 1000)
				for _, path := range []string{"/boards", "/types", "/boards/" + initial.ID} {
					b.Navigate(testOrigin + path)
					b.Run(`await wait(()=>document.body.dataset.ready==='true');assert(document.querySelectorAll('h1').length===1,'one heading');assert(document.documentElement.scrollWidth<=innerWidth,'page overflow');assert([...document.images].every(i=>i.complete&&i.naturalWidth),'assets loaded');assert(cspErrors.length===0,'CSP');`)
					if width == 390 || width == 1440 {
						label := "board"
						if path == "/boards" {
							label = "boards"
						}
						if path == "/types" {
							label = "types"
						}
						screenshot(t, b, label, theme, width)
					}
				}
			}
			b.Viewport(1440, 1000)
			b.Run(`el('[data-column="2"]').scrollIntoView({block:'center',inline:'nearest'});`)
			dragCard(b)
			b.Run(`await wait(()=>document.querySelector('[data-column="2"] .ticket'));assert(el('[data-column="2"] .ticket .ticket-title').textContent==='A reading corner','native card movement persisted');`)
			b.Navigate(testOrigin + "/types")
			b.Run(`window.shell=el('.topbar');el('#type-name').value='Writing pipeline';el('#type-name').dispatchEvent(new Event('input',{bubbles:true}));el('#type-description').value='Use **Markdown**.';el('#type-description').dispatchEvent(new Event('input',{bubbles:true}));el('#add-column').click();el('.column-row:last-child input').value='Publish';el('#type-form').requestSubmit();await wait(()=>document.querySelectorAll('.type-card').length===4);assert(el('.type-card:last-child .markdown strong').textContent==='Markdown','saved type Markdown');el('.type-card:last-child [data-use-type]').click();el('#board-name').value='Editorial';el('#board-form').requestSubmit();await wait(()=>!!document.querySelector('#board-heading')&&el('#board-heading').textContent==='Editorial');assert(el('.topbar')===shell,'creation keeps shell');assert(location.pathname.startsWith('/boards/'),'URL');window.createdURL=location.href;el('[data-add="0"]').click();el('#quick-title').value='Draft the article';el('#quick-title').dispatchEvent(new Event('input',{bubbles:true}));el('#quick-description').value='**Keep this detail**';el('#quick-description').dispatchEvent(new Event('input',{bubbles:true}));`)
			fail.Store(true)
			b.Run(`el('#quick-form').requestSubmit();await wait(()=>el('#quick-feedback').textContent.includes('draft is kept'));assert(el('#quick-title').value==='Draft the article','failed save retains draft');`)
			fail.Store(false)
			b.Run(`el('#quick-form').requestSubmit();await wait(()=>document.querySelectorAll('.ticket').length===1);window.cardID=el('.ticket').dataset.card;el('[data-color]').click();el('[data-swatch=Violet]').click();await wait(()=>el('.ticket').classList.contains('tone-violet'));el('[data-pick-card]').click();el('[data-place-card="1"][data-before="end"]').click();await wait(()=>el('.ticket').closest('.column').dataset.column==='1');el('[data-pick-column="1"]').click();el('[data-place-column="0"]').click();await wait(()=>document.querySelector('[data-column="0"] .ticket'));assert(el('[data-column="0"] h2').textContent==='Doing','column reorder keeps card');el('[data-edit]').click();assert(el('#card-description').value==='**Keep this detail**','description loaded');el('#card-title').value='Revised article';el('#card-form').requestSubmit();await wait(()=>!el('#card-dialog').open);assert(el('.ticket-title').textContent==='Revised article','edit persisted');`)
			var createdURL string
			json.Unmarshal(b.Eval(`createdURL`), &createdURL)
			b.Navigate(createdURL)
			b.Run(`await wait(()=>document.body.dataset.ready==='true');window.shell=el('.topbar');assert(el('.ticket-title').textContent==='Revised article','reload durability');assert(el('.ticket').classList.contains('tone-violet'),'color durability');assert(el('[data-column="0"] h2').textContent==='Doing','column durability');el('[data-add="0"]').click();el('#quick-title').value='Conflict draft';el('#quick-title').dispatchEvent(new Event('input',{bubbles:true}));`)
			var currentURL string
			json.Unmarshal(b.Eval(`location.pathname.split('/').pop()`), &currentURL)
			current, e := s.Board(t.Context(), owner, currentURL)
			if e != nil {
				t.Fatal(e)
			}
			_, e = s.Change(t.Context(), owner, current.ID, store.Change{Kind: "move_column", Revision: current.Revision, ColumnID: current.ColumnIDs[0]})
			if e != nil {
				t.Fatal(e)
			}
			b.Run(`el('#quick-form').requestSubmit();await wait(()=>el('#quick-feedback').textContent.includes('saved board changed'));assert(el('#quick-title').value==='Conflict draft','conflict retains draft');el('#reload-current').click();await wait(()=>el('#reload-current').hidden);assert(el('#quick-title').value==='Conflict draft','reload retains draft');assert(el('#quick-card').closest('.column').querySelector('h2').textContent==='Doing','draft follows stable column ID');el('#quick-form').requestSubmit();await wait(()=>document.querySelectorAll('.ticket').length===2);el('.sidebar a[href="/boards"]').click();await wait(()=>!!document.querySelector('#boards-list'));assert(el('.topbar')===shell,'navigation keeps header');el('.sidebar a[href="/types"]').click();await wait(()=>!!document.querySelector('#type-form'));el('#type-name').value='Unsaved';el('#type-name').dispatchEvent(new Event('input',{bubbles:true}));el('.sidebar a[href="/boards"]').click();await frame();assert(!!document.querySelector('#type-form'),'guard retained draft');assert(el('#type-name').value==='Unsaved','guard preserved input');el('#reset-type').click();el('.sidebar a[href="/boards"]').click();await wait(()=>!!document.querySelector('#boards-list'));el('.board-tile h2 a').click();await wait(()=>!!document.querySelector('#board-heading'));history.back();await wait(()=>!!document.querySelector('#boards-list'));history.forward();await wait(()=>!!document.querySelector('#board-heading'));assert(document.querySelectorAll('.column').length===4,'history restores live hooks');assert(cspErrors.length===0,'final CSP');`)
			b.AssertNoErrors()
		})
	}
}
func screenshot(t *testing.T, b *browser.Browser, name, theme string, width int) {
	t.Helper()
	b.Run(`window.scrollTo(0,0);await frame();`)
	var shot struct {
		Data string `json:"data"`
	}
	if e := json.Unmarshal(b.Call("Page.captureScreenshot", map[string]any{"format": "png", "captureBeyondViewport": false}), &shot); e != nil {
		t.Fatal(e)
	}
	raw, e := base64.StdEncoding.DecodeString(shot.Data)
	if e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(browser.Root(), "docs", "screenshots")
	if e = os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	suffix := "desktop"
	if width < 700 {
		suffix = "mobile"
	}
	if e = os.WriteFile(filepath.Join(dir, name+"-"+theme+"-"+suffix+".png"), raw, 0644); e != nil {
		t.Fatal(e)
	}
}

func dragCard(b *browser.Browser) {
	var p struct{ X1, Y1, X2, Y2 float64 }
	json.Unmarshal(b.Eval(`(()=>{const a=document.querySelector('[data-column="0"] .ticket .drag-handle').getBoundingClientRect(),b=document.querySelector('[data-column="2"]').getBoundingClientRect();return {X1:a.x+a.width/2,Y1:a.y+a.height/2,X2:b.x+b.width/2,Y2:b.bottom-60}})()`), &p)
	b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": p.X1, "y": p.Y1})
	b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mousePressed", "x": p.X1, "y": p.Y1, "button": "left", "buttons": 1, "clickCount": 1})
	for i := 1; i <= 12; i++ {
		v := float64(i) / 12
		b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": p.X1 + (p.X2-p.X1)*v, "y": p.Y1 + (p.Y2-p.Y1)*v, "button": "left", "buttons": 1})
	}
	b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mouseReleased", "x": p.X2, "y": p.Y2, "button": "left", "buttons": 0, "clickCount": 1})
}
