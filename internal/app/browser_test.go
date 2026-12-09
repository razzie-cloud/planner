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
			for i, title := range []string{"A reading corner", "Try a herb garden", "Pick photos"} {
				initial, e = s.Change(t.Context(), owner, initial.ID, store.Change{Kind: "create_card", Revision: initial.Revision, ID: uuid.NewString(), Title: title, Description: "**The details** worth keeping.\n\n- A useful list\n- [A local link](#board-heading)", Color: []string{"Gold", "Gold", "Teal"}[i], ColumnID: initial.ColumnIDs[0]})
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
					b.Run(`await wait(()=>document.body.dataset.ready==='true');assert(document.querySelectorAll('h1').length===1,'one heading');assert(document.documentElement.scrollWidth<=innerWidth,'page overflow');assert([...document.images].every(i=>i.complete&&i.naturalWidth),'assets loaded');assert(cspErrors.length===0,'CSP');assert(document.querySelectorAll('.board-links a').length===1,'board listed on every screen');assert(parseFloat(getComputedStyle(el('.board-links')).marginLeft)>0,'board links indented');`)
					if path == "/boards" {
						b.Run(`assert(el('.color-count.tone-gold').textContent==='2','gold count');assert(el('.color-count.tone-teal').textContent==='1','teal count');el('#new-board').click();assert(el('#board-create').open,'creation is modal');const box=el('#board-create article').getBoundingClientRect();assert(box.left>=0&&box.right<=innerWidth,'creation fits viewport');assert(Math.abs(box.left+box.width/2-innerWidth/2)<2,'creation centered');assert(document.activeElement.id==='board-name','name focused');`)
						if width == 390 || width == 1440 {
							screenshot(t, b, "new-board", theme, width)
						}
						b.Escape()
						b.Run(`await wait(()=>!el('#board-create').open);assert(document.activeElement.id==='new-board','Escape restores creation focus');`)
					}
					if path == "/boards/"+initial.ID {
						b.Run(`el('#rename-board').click();const box=el('#rename-dialog article').getBoundingClientRect();assert(box.left>=0&&box.right<=innerWidth,'rename fits');assert(document.activeElement.id==='rename-name','rename focuses name');`)
						if width == 390 || width == 1440 {
							screenshot(t, b, "rename-board", theme, width)
						}
						b.Escape()
						b.Run(`await wait(()=>!el('#rename-dialog').open);assert(document.activeElement.id==='rename-board','rename cancel focus');`)
						b.Run(`el('[data-edit]').click();const box=el('#card-dialog article').getBoundingClientRect();assert(box.left>=0&&box.right<=innerWidth,'editor fits');assert(!!el('#delete-card'),'delete in editor');`)
						if width == 390 || width == 1440 {
							screenshot(t, b, "edit-card", theme, width)
						}
						b.Escape()
						b.Run(`await wait(()=>!el('#card-dialog').open);`)
						b.Run(`assert(el('.ticket-summary strong').textContent==='The details','board Markdown');assert(document.querySelectorAll('.ticket-summary li').length===6,'Markdown lists');el('.ticket-summary strong').click();assert(el('#card-dialog').open,'card body opens editor');el('#card-description').value='<script>alert(1)</script>\n\n![No remote images](https://external.invalid/image.png)\n\n[Unsafe](javascript:alert(1))';el('#card-description').dispatchEvent(new Event('input',{bubbles:true}));assert(!document.querySelector('#card-description-preview img,#card-description-preview script,#card-description-preview a[href^="javascript:"]'),'safe local Markdown');el('#card-dialog [data-close]').click();await frame();el('.ticket-summary a').click();assert(!el('#card-dialog').open,'Markdown links remain independent');el('[data-color]').click();assert(document.querySelectorAll('[data-swatch]').length===12,'twelve colors');const picker=el('#color-picker'),box=picker.getBoundingClientRect();assert(getComputedStyle(picker).gridTemplateColumns.split(' ').length===4,'four swatch columns');assert(box.left>=0&&box.right<=innerWidth&&box.top>=0&&box.bottom<=innerHeight,'picker fits viewport');assert(!el('#card-dialog').open,'color control independent');el('[data-swatch="Gold"]').focus();`)
						if width == 390 || width == 1440 {
							screenshot(t, b, "colors", theme, width)
						}
						b.Call("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "ArrowDown", "code": "ArrowDown", "windowsVirtualKeyCode": 40})
						b.Run(`assert(document.activeElement.dataset.swatch==='Cyan','arrow down follows four-column grid');el('#color-picker').hidePopover();`)
					}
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
			b.Run(`window.shell=el('.topbar');el('#type-name').value='Writing pipeline';el('#type-name').dispatchEvent(new Event('input',{bubbles:true}));el('#type-description').value='Use **Markdown**.';el('#type-description').dispatchEvent(new Event('input',{bubbles:true}));el('#add-column').click();el('.column-row:last-child input').value='Publish';el('#type-form').requestSubmit();await wait(()=>document.querySelectorAll('.type-card').length===4);assert(el('.type-card:last-child .markdown strong').textContent==='Markdown','saved type Markdown');el('.type-card:last-child [data-use-type]').click();el('#board-name').value='Editorial';el('#board-form').requestSubmit();await wait(()=>!!document.querySelector('#board-heading')&&el('#board-heading').textContent==='Editorial');assert(el('.topbar')===shell,'creation keeps shell');assert(location.pathname.startsWith('/boards/'),'URL');window.createdURL=location.href;assert(document.querySelectorAll('.board-links a').length===2,'all boards listed after creation');assert(el('.board-links [aria-current=page]').textContent==='Editorial','selected board marked');el('.board-links a:not([aria-current])').click();await wait(()=>el('#board-heading')?.textContent==='Home projects');assert(el('.topbar')===shell,'sidebar navigation keeps header');assert(el('.board-links a').textContent==='Editorial','viewing does not reorder');el('#rename-board').click();el('#rename-form').requestSubmit();await wait(()=>!el('#rename-dialog').open);assert(el('.board-links a').textContent==='Home projects','saved board moves to top');el('.board-links a:not([aria-current])').click();await wait(()=>el('#board-heading')?.textContent==='Editorial');assert(el('.board-links a').textContent==='Home projects','navigation retains activity order');el('[data-add="0"]').click();el('#quick-title').value='Draft the article';el('#quick-title').dispatchEvent(new Event('input',{bubbles:true}));el('#quick-description').value='**Keep this detail**';el('#quick-description').dispatchEvent(new Event('input',{bubbles:true}));`)
			fail.Store(true)
			b.Run(`el('#quick-form').requestSubmit();await wait(()=>el('#quick-feedback').textContent.includes('draft is kept'));assert(el('#quick-title').value==='Draft the article','failed save retains draft');assert(el('.board-links a').textContent==='Home projects','failed save retains activity order');`)
			fail.Store(false)
			b.Run(`el('#quick-form').requestSubmit();await wait(()=>document.querySelectorAll('.ticket').length===1);assert(el('.board-links a').textContent==='Editorial','card save moves board to top');window.cardID=el('.ticket').dataset.card;el('[data-color]').click();el('[data-swatch=Pink]').click();await wait(()=>el('.ticket').classList.contains('tone-pink'));el('[data-pick-card]').click();el('[data-place-card="1"][data-before="end"]').click();await wait(()=>el('.ticket').closest('.column').dataset.column==='1');el('[data-pick-column="1"]').click();el('[data-place-column="0"]').click();await wait(()=>document.querySelector('[data-column="0"] .ticket'));assert(el('[data-column="0"] h2').textContent==='Doing','column reorder keeps card');el('[data-edit]').click();assert(el('#card-description').value==='**Keep this detail**','description loaded');el('#card-title').value='Revised article';el('#card-form').requestSubmit();await wait(()=>!el('#card-dialog').open);assert(el('.ticket-title').textContent==='Revised article','edit persisted');`)
			var createdURL string
			json.Unmarshal(b.Eval(`createdURL`), &createdURL)
			b.Navigate(createdURL)
			b.Run(`await wait(()=>document.body.dataset.ready==='true');window.shell=el('.topbar');assert(el('.ticket-title').textContent==='Revised article','reload durability');assert(el('.ticket').classList.contains('tone-pink'),'color durability');assert(el('[data-column="0"] h2').textContent==='Doing','column durability');el('[data-add="0"]').click();el('#quick-title').value='Conflict draft';el('#quick-title').dispatchEvent(new Event('input',{bubbles:true}));`)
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
			b.Run(`el('#rename-board').click();el('#rename-name').value='Editorial renamed';el('#rename-name').dispatchEvent(new Event('input',{bubbles:true}));`)
			fail.Store(true)
			b.Run(`el('#rename-form').requestSubmit();await wait(()=>el('#rename-form .form-feedback').textContent.includes('draft is kept'));assert(el('#rename-name').value==='Editorial renamed','rename failure keeps draft');`)
			fail.Store(false)
			current, e = s.Board(t.Context(), owner, currentURL)
			if e != nil {
				t.Fatal(e)
			}
			_, e = s.Change(t.Context(), owner, current.ID, store.Change{Kind: "rename_board", Revision: current.Revision, Name: "Renamed elsewhere"})
			if e != nil {
				t.Fatal(e)
			}
			b.Run(`el('#rename-form').requestSubmit();await wait(()=>!el('#rename-form [data-reload-board]').hidden);el('#rename-form [data-reload-board]').click();await wait(()=>el('#reload-current').hidden);assert(el('#rename-name').value==='Editorial renamed','rename reload keeps draft');el('#rename-form').requestSubmit();await wait(()=>!el('#rename-dialog').open);assert(el('#board-heading').textContent==='Editorial renamed','heading renamed');assert(el('.board-links [aria-current]').textContent==='Editorial renamed','sidebar renamed');assert(document.title.startsWith('Editorial renamed'),'title renamed');el('[data-add="0"]').click();el('#quick-title').value='Delete this task';el('#quick-form').requestSubmit();await wait(()=>document.querySelectorAll('.ticket').length===3);el('.ticket:last-child [data-edit]').click();window.confirm=()=>false;el('#delete-card').click();await frame();assert(document.querySelectorAll('.ticket').length===3,'cancel retains card');window.confirm=()=>true;`)
			fail.Store(true)
			b.Run(`el('#card-title').value='Keep draft';el('#card-title').dispatchEvent(new Event('input',{bubbles:true}));el('#delete-card').click();await wait(()=>el('#card-feedback').textContent.includes('draft is kept'));assert(el('#card-dialog').open&&el('#card-title').value==='Keep draft','delete failure keeps editor draft');`)
			fail.Store(false)
			current, e = s.Board(t.Context(), owner, currentURL)
			if e != nil {
				t.Fatal(e)
			}
			_, e = s.Change(t.Context(), owner, current.ID, store.Change{Kind: "rename_board", Revision: current.Revision, Name: current.Name})
			if e != nil {
				t.Fatal(e)
			}
			b.Run(`el('#delete-card').click();await wait(()=>!el('#card-form [data-reload-board]').hidden);el('#card-form [data-reload-board]').click();await wait(()=>el('#reload-current').hidden);assert(el('#card-title').value==='Keep draft','delete reload keeps draft');el('#delete-card').click();await wait(()=>!el('#card-dialog').open);assert(document.querySelectorAll('.ticket').length===2,'card removed');assert(document.activeElement.id==='new-card','delete returns focus');window.confirm=()=>false;`)
			b.Run(`window.shell=el('.topbar');el('.sidebar a[href="/boards"]').click();await wait(()=>!!document.querySelector('#boards-list'));`)
			var tile struct{ X, Y float64 }
			json.Unmarshal(b.Eval(`(()=>{const box=document.querySelector('.board-tile').getBoundingClientRect();return {X:box.right-12,Y:box.bottom-12}})()`), &tile)
			b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": tile.X, "y": tile.Y})
			b.Run(`assert(getComputedStyle(el('.board-tile')).outlineColor==='rgb(196, 155, 68)','gold tile hover outline');`)
			b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mousePressed", "x": tile.X, "y": tile.Y, "button": "left", "buttons": 1, "clickCount": 1})
			b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mouseReleased", "x": tile.X, "y": tile.Y, "button": "left", "buttons": 0, "clickCount": 1})
			b.Run(`await wait(()=>!!document.querySelector('#board-heading'));assert(el('#board-heading').textContent==='Editorial renamed','whole tile opens board');el('[data-edit]').focus();assert(getComputedStyle(el('.ticket')).outlineColor==='rgb(196, 155, 68)','gold card focus outline');el('#delete-board').click();assert(el('#delete-dialog').open,'delete confirmation');el('#delete-dialog [data-close]').click();await frame();assert(document.activeElement.id==='delete-board','cancel restores focus');el('#delete-board').click();`)
			fail.Store(true)
			b.Run(`el('#confirm-delete').click();await wait(()=>el('#delete-feedback').textContent.includes('draft is kept'));assert(el('#delete-dialog').open,'failed deletion stays open');assert(document.querySelectorAll('.ticket').length===2,'failed deletion preserves board');`)
			fail.Store(false)
			current, e = s.Board(t.Context(), owner, currentURL)
			if e != nil {
				t.Fatal(e)
			}
			_, e = s.Change(t.Context(), owner, current.ID, store.Change{Kind: "color", Revision: current.Revision, ID: current.Cards[0].ID, Color: "Lime"})
			if e != nil {
				t.Fatal(e)
			}
			b.Run(`el('#confirm-delete').click();await wait(()=>!el('#delete-reload').hidden);assert(el('#delete-feedback').textContent.includes('saved board changed'),'stale deletion rejected');el('#delete-reload').click();await wait(()=>!el('#delete-dialog').open);assert(el('#reload-current').hidden,'delete reload refreshes revision');el('#delete-board').click();el('#confirm-delete').click();await wait(()=>!!document.querySelector('#boards-list'));assert(document.querySelectorAll('.board-tile').length===1,'deleted board removed');assert(el('.topbar')===shell,'deletion keeps shell');assert(location.pathname==='/boards','deletion navigates overview');el('.board-tile h2 a').click();await wait(()=>!!document.querySelector('#board-heading'));el('#delete-board').click();el('#confirm-delete').click();await wait(()=>!!document.querySelector('#boards-list'));assert(!el('#boards-empty').hidden,'last deletion shows empty state');el('[data-create-board]').click();assert(el('#board-create').open,'empty state opens modal');el('#board-create [data-close-board]').click();await frame();assert(cspErrors.length===0,'final CSP');`)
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
