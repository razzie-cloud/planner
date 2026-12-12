package app

import (
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/razzie-cloud/planner/internal/config"
	"github.com/razzie-cloud/planner/internal/store"
	"github.com/razzie-cloud/planner/tests/browser"
)

func TestBrowserColorNames(t *testing.T) {
	if os.Getenv("CHROMIUM_EXECUTABLE_PATH") == "" {
		t.Skip("set CHROMIUM_EXECUTABLE_PATH")
	}
	for _, language := range []string{"en", "hu"} {
		t.Run(language, func(t *testing.T) {
			s := testStorage(t)
			owner := uuid.New()
			board, err := s.CreateBoard(t.Context(), owner, uuid.NewString(), "Colors board", "simple")
			if err != nil {
				t.Fatal(err)
			}
			board, err = s.Change(t.Context(), owner, board.ID, store.Change{Kind: "create_card", Revision: board.Revision, ID: uuid.NewString(), Title: "Task", Color: "Gold", ColumnID: board.ColumnIDs[0]})
			if err != nil {
				t.Fatal(err)
			}
			signer := newTestSigner(t, testOrigin)
			handler, err := New(config.Config{Origin: testOrigin}, s, signer.verifier, nil)
			if err != nil {
				t.Fatal(err)
			}
			var fail atomic.Bool
			b := browser.Start(func(req browser.Request) browser.Response {
				if !strings.HasPrefix(req.URL, testOrigin+"/") {
					t.Errorf("unexpected external request %s", req.URL)
					return browser.Response{Status: 403}
				}
				if fail.Load() && req.Method == "POST" {
					return browser.Response{Status: 503, Type: "application/json", Body: []byte(`{"error":"Save unavailable"}`)}
				}
				r := httptest.NewRequest(req.Method, req.URL, strings.NewReader(req.PostData))
				for k, v := range req.Headers {
					r.Header.Set(k, v)
				}
				r.Header.Set("Accept-Language", language)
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
					b.Navigate(testOrigin + "/boards/" + board.ID)
					b.Run(`await wait(()=>document.body.dataset.ready==='true');el('#filter-board').click();el('#name-colors').click();assert(el('#color-names-dialog').open,'names dialog opens');assert(el('#color-names-heading').textContent===(document.documentElement.lang==='hu'?'Színek elnevezése':'Name colors'),'localized dialog');assert(document.querySelectorAll('[data-color-name]').length===12,'all colors');assert(document.activeElement.id==='color-name-Slate','initial focus');assert([...document.querySelectorAll('[data-color-name]')].every(e=>e.value===''),'initial defaults');const box=el('#color-names-dialog article').getBoundingClientRect();assert(box.left>=0&&box.right<=innerWidth&&box.top>=0&&box.bottom<=innerHeight,'dialog fits');const rows=[...document.querySelectorAll('.color-name-row')],fields=rows.map(row=>row.querySelector('input').getBoundingClientRect());assert(Math.max(...fields.map(r=>r.left))-Math.min(...fields.map(r=>r.left))<2&&Math.max(...fields.map(r=>r.right))-Math.min(...fields.map(r=>r.right))<2,'shared field edges');assert(Math.max(...fields.map(r=>r.height))-Math.min(...fields.map(r=>r.height))<2,'field heights');assert(rows.every(row=>{const dot=row.querySelector('.color-dot').getBoundingClientRect(),label=row.querySelector('label').getBoundingClientRect(),input=row.querySelector('input').getBoundingClientRect();return Math.abs(dot.top+dot.height/2-(label.top+label.height/2))<2&&Math.abs(label.top+label.height/2-(input.top+input.height/2))<2}),'label/dot/input centerlines');assert(fields.every(r=>r.right<=box.right),'fields contained');assert(rows.every(row=>{const label=row.querySelector('label');return label.scrollWidth<=label.clientWidth}),'color labels fit beside fields');const actions=[...document.querySelectorAll('#color-names-form .dialog-actions button')].map(e=>e.getBoundingClientRect());assert(Math.abs(actions[0].height-actions[1].height)<2,'action heights');el('#color-name-Gold').value='Canceled';el('#color-names-dialog [data-close]').click();await frame();assert(!el('#color-names-dialog').open&&document.activeElement.id==='filter-board','cancel focus');el('#new-card').click();el('#quick-title').value='Keep composer';el('#quick-title').dispatchEvent(new Event('input',{bubbles:true}));window.composer=el('#quick-card');el('#filter-board').click();el('#name-colors').click();assert(el('#color-name-Gold').value==='','cancel discarded names');el('#color-name-Gold').value='Urgent <work> "now"';el('#color-name-Gold').dispatchEvent(new Event('input',{bubbles:true}));el('#color-name-Blue').value='Your boards';`)
					saveLocaleScreenshot(t, b, "planner-color-names-"+language+"-"+theme+"-"+strconv.Itoa(width))
					b.Run(`el('#color-names-form').requestSubmit();await wait(()=>!el('#color-names-dialog').open);await frame();assert(document.activeElement.id==='filter-board','save focus');assert(el('#quick-card')===composer&&el('#quick-title').value==='Keep composer','save keeps composer draft');el('[data-cancel-quick]').click();assert(el('#feedback').textContent===(document.documentElement.lang==='hu'?'Színnevek mentve.':'Color names saved.'),'localized save status');el('#filter-board').click();const expected=(document.documentElement.lang==='hu'?'Arany':'Gold')+': Urgent <work> "now"';assert(el('[data-swatch=Gold]').title===expected&&el('[data-swatch=Gold]').getAttribute('aria-label')===expected,'safe named filter tooltip');assert(el('[data-swatch=Blue]').title.endsWith(': Your boards'),'user name never translated');assert(el('[data-swatch=Teal]').title===(document.documentElement.lang==='hu'?'Pávakék':'Teal'),'unnamed default');const picker=el('#color-picker').getBoundingClientRect();assert(picker.left>=0&&picker.right<=innerWidth&&picker.top>=0&&picker.bottom<=innerHeight,'extended filter picker fits');`)
					saveLocaleScreenshot(t, b, "planner-named-filter-"+language+"-"+theme+"-"+strconv.Itoa(width))
					b.Run(`el('[data-swatch=Gold]').click();assert(el('#filter-board').title.endsWith('Urgent <work> "now"'),'active filter tooltip');assert(el('[data-color]').title.includes('Urgent <work> "now"'),'card color tooltip');el('[data-color]').click();assert(el('[data-swatch=Gold]').title.includes('Urgent <work> "now"'),'card picker tooltip');el('#color-picker').hidePopover();el('[data-edit]').click();el('#editor-color button').click();assert(el('[data-swatch=Gold]').getAttribute('aria-label').includes('Urgent <work> "now"'),'editor picker accessible name');el('#color-picker').hidePopover();el('#card-dialog [data-close]').click();`)
					b.Navigate(testOrigin + "/boards/" + board.ID)
					b.Run(`await wait(()=>document.body.dataset.ready==='true');el('#filter-board').click();assert(el('[data-swatch=Gold]').title.includes('Urgent <work> "now"'),'persisted after navigation');el('#name-colors').click();assert(el('#color-name-Gold').value==='Urgent <work> "now"','saved value safely restored');el('#color-name-Gold').value='';el('#color-name-Blue').value='';el('#color-names-form').requestSubmit();await wait(()=>!el('#color-names-dialog').open);el('#filter-board').click();assert(el('[data-swatch=Gold]').title===(document.documentElement.lang==='hu'?'Arany':'Gold'),'clear restores default');el('#color-picker').hidePopover();assert(cspErrors.length===0,'production CSP');assert(document.documentElement.scrollWidth<=innerWidth,'no page overflow');`)
				}
			}
			// Failed and stale saves retain drafts; reload never replays automatically.
			b.Run(`el('#filter-board').click();el('#name-colors').click();el('#color-name-Gold').value='Retained draft';el('#color-name-Gold').dispatchEvent(new Event('input',{bubbles:true}));window.confirm=()=>false;el('.sidebar a[href="/types"]').click();await frame();assert(el('#color-names-dialog').open&&el('#color-name-Gold').value==='Retained draft','navigation guard preserves names');`)
			fail.Store(true)
			b.Run(`el('#color-names-form').requestSubmit();await wait(()=>el('#color-names-form .form-feedback').textContent==='Save unavailable');assert(el('#color-names-dialog').open&&el('#color-name-Gold').value==='Retained draft','failed save retains names');assert(!el('#color-names-form [type=submit]').disabled,'retry enabled');`)
			fail.Store(false)
			current, err := s.Board(t.Context(), owner, board.ID)
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.Change(t.Context(), owner, board.ID, store.Change{Kind: "color_names", Revision: current.Revision, ColorNames: map[string]string{"Gold": "Other tab"}})
			if err != nil {
				t.Fatal(err)
			}
			b.Run(`el('#color-names-form').requestSubmit();await wait(()=>!el('#color-names-form [data-reload-board]').hidden);assert(el('#color-name-Gold').value==='Retained draft','stale save keeps draft');el('#color-names-form [data-reload-board]').click();await wait(()=>el('#color-names-form [data-reload-board]').hidden);assert(el('#color-names-dialog').open&&el('#color-name-Gold').value==='Retained draft','reload keeps draft for explicit retry');`)
			current, err = s.Board(t.Context(), owner, board.ID)
			if err != nil || current.ColorNames["Gold"] != "Other tab" {
				t.Fatal("reload replayed stale labels", current, err)
			}
			b.Run(`el('#color-names-form').requestSubmit();await wait(()=>!el('#color-names-dialog').open);await frame();assert(document.activeElement.id==='filter-board','retry focus');el('#filter-board').click();assert(el('[data-swatch=Gold]').title.endsWith(': Retained draft'),'explicit retry saves draft');el('#name-colors').click();`)
			b.Escape()
			b.Run(`assert(!el('#color-names-dialog').open&&document.activeElement.id==='filter-board','Escape returns focus');assert(cspErrors.length===0,'final CSP');`)
		})
	}
}
