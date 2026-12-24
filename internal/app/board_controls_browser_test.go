package app

import (
	"encoding/json"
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

func TestBrowserBoardControls(t *testing.T) {
	if os.Getenv("CHROMIUM_EXECUTABLE_PATH") == "" {
		t.Skip("set CHROMIUM_EXECUTABLE_PATH")
	}
	for _, language := range []string{"en", "hu"} {
		t.Run(language, func(t *testing.T) {
			s := testStorage(t)
			owner := uuid.New()
			boards := make([]store.Board, 4)
			for i := range boards {
				var err error
				boards[i], err = s.CreateBoard(t.Context(), owner, uuid.NewString(), "Board <"+strconv.Itoa(i)+">", "simple")
				if err != nil {
					t.Fatal(err)
				}
				if i == 0 {
					for _, color := range []string{"Gold", "Teal"} {
						boards[i], err = s.Change(t.Context(), owner, boards[i].ID, store.Change{Kind: "create_card", Revision: boards[i].Revision, ID: uuid.NewString(), Title: color + " task", Color: color, ColumnID: boards[i].ColumnIDs[0]})
						if err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			_, err := s.Change(t.Context(), owner, boards[1].ID, store.Change{Kind: "pin_board", Revision: boards[1].Revision, Pinned: true})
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
			ids := []string{boards[0].ID, boards[1].ID, boards[2].ID, boards[3].ID}
			raw, _ := json.Marshal(ids)
			b.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `window.ids=` + string(raw) + `;window.cspErrors=[];addEventListener('securitypolicyviolation',e=>cspErrors.push(e.violatedDirective));`})
			for _, theme := range []string{"light", "dark"} {
				b.Call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": theme}}})
				for _, width := range []int{320, 390, 768, 1024, 1200, 1440, 2560} {
					b.Viewport(width, 1000)
					b.Navigate(testOrigin + "/boards")
					b.Run(`await wait(()=>document.body.dataset.ready==='true');window.shell=el('.topbar');const order=()=>[...document.querySelectorAll('.board-tile')].map(e=>e.dataset.board).join();assert(order()===[ids[1],ids[3],ids[2],ids[0]].join(),'pinned board first');const pin=el('[data-pin="'+ids[1]+'"]');assert(pin.getAttribute('aria-pressed')==='true','pin state');assert(pin.getAttribute('aria-label').includes('Board <1>'),'escaped accessible board name');pin.scrollIntoView({block:'center'});const box=pin.getBoundingClientRect();assert(pin.contains(document.elementFromPoint(box.x+box.width/2,box.y+box.height/2)),'pin independently clickable');el('[data-pin="'+ids[0]+'"]').click();await wait(()=>el('[data-pin="'+ids[0]+'"]').getAttribute('aria-pressed')==='true');assert(order()===[ids[1],ids[0],ids[3],ids[2]].join(),'each group retains activity order');assert(location.pathname==='/boards'&&el('.topbar')===shell,'pin preserves overview and shell');assert(document.documentElement.scrollWidth<=innerWidth,'overview overflow');`)
					saveLocaleScreenshot(t, b, "planner-pins-"+language+"-"+theme+"-"+strconv.Itoa(width))
					b.Run(`el('[data-pin="'+ids[0]+'"]').click();await wait(()=>el('[data-pin="'+ids[0]+'"]').getAttribute('aria-pressed')==='false');assert([...document.querySelectorAll('.board-tile')].map(e=>e.dataset.board).join()===[ids[1],ids[3],ids[2],ids[0]].join(),'unpin preserves activity');el('.board-tile[data-board="'+ids[0]+'"] h2 a').click();await wait(()=>!!document.querySelector('#filter-board'));assert(el('.topbar')===shell,'board keeps shell');
						const actions=[...document.querySelectorAll('.board-actions > button,#board-views,#filter-column,#filter-board')];
						assert(actions.map(e=>e.id).join()==='new-card,board-views,filter-column,filter-board','control order');
						window.checkToolbar=()=>{
							const list=el('[data-view=list]').getAttribute('aria-pressed')==='true';
							assert(visible(el('#filter-column'))===list,'column filter only in list');
							const remove=el('#board-scroll + #delete-board');
							const link=remove.getBoundingClientRect(),scroll=el('#board-scroll').getBoundingClientRect();
							assert(Math.abs(link.top-scroll.bottom)<1&&Math.abs(link.left-scroll.left)<1,'delete immediately beneath board at left');
							if(!list){
								const last=el('.column').getBoundingClientRect();
								assert(Math.abs(last.left-link.left)<3&&link.top-last.bottom<24,'delete follows visible column edge');
							}
							assert(link.bottom<=el('.workspace-footer').getBoundingClientRect().top&&getComputedStyle(remove).textDecorationLine==='underline','delete above footer');
							const controls=actions.filter(visible).map(e=>e.getBoundingClientRect());
							assert(controls.every(r=>r.left>=0&&r.right<=innerWidth),'controls fit');
							const toggle=controls[1];
							const views=[...el('#board-views').querySelectorAll('button')].map(e=>e.getBoundingClientRect());
							assert(controls.every(r=>r.height===40),'matching outer control heights');
							assert(views.every(r=>r.top-toggle.top===5&&toggle.bottom-r.bottom===5),'centered view segments');
							const style=s=>getComputedStyle(el(s));
							const primary=style('#new-card'),selected=style('#board-views [aria-pressed=true]');
							const surface=style('#board-views');
							assert(selected.color===surface.color&&style('#board-views [aria-pressed=false]').backgroundColor==='rgba(0, 0, 0, 0)','highlight only selected view');
							assert(primary.backgroundColor!==selected.backgroundColor&&selected.backgroundColor!==surface.backgroundColor,'distinct primary and selected surfaces');
							for (const selector of ['#filter-column','#filter-board']){
								const filter=style(selector);
								assert(filter.backgroundColor===surface.backgroundColor&&filter.borderColor===surface.borderColor,'shared toolbar surface and border');
							}
							assert(style('#filter-column').backgroundImage===style('#filter-board').backgroundImage,'matching filter chevrons');
							if(innerWidth>=960){
								assert(controls.slice(2).every(r=>r.top===toggle.top&&r.bottom===toggle.bottom),'filters align with view frame');
							}
							if(innerWidth>=1200){
								assert(controls.every(r=>r.top===toggle.top),'aligned desktop button edges');
								assert(controls.every((r,i)=>!i||r.left-controls[i-1].right===8),'even toolbar spacing');
								assert(controls[1].width<220&&controls.slice(2).every(r=>r.width<180),'bounded control widths');
							}
						};
						checkToolbar();
						const hu=document.documentElement.lang==='hu';
						const pen=el('#board-heading + #rename-board');
						assert(pen.getAttribute('aria-label')===(hu?'Tábla átnevezése':'Rename board') && !pen.textContent.trim(),'localized rename icon');
						const title=el('#board-heading').getBoundingClientRect(),icon=pen.querySelector('svg').getBoundingClientRect();
						assert(icon.left>title.right&&icon.left-title.right<16&&Math.abs(icon.top+icon.height/2-title.top-title.height/2)<2,'pen beside title');
						const create=el('#new-card').getBoundingClientRect();
						assert(Math.abs(create.top+create.height/2-icon.top-icon.height/2)<2,'new card aligns with rename');
						const filter=el('#filter-board'),dots=[...filter.querySelectorAll('.color-dot')].map(e=>e.getBoundingClientRect());
						assert(filter.textContent===(hu?'Színszűrő':'Color filter') && filter.scrollWidth<=filter.clientWidth,'localized filter fits');
						const text=document.createRange();text.selectNodeContents(filter.lastChild);
						const label=text.getBoundingClientRect();
						assert(filter.getBoundingClientRect().right-label.right>=36,'space reserved for chevron');
						assert(label.height<20&&Math.abs(dots[0].top+dots[0].height/2-label.top-label.height/2)<2,'palette aligned with filter label');
						assert(dots.length===3&&dots.every((r,i)=>!i||r.top===dots[0].top&&r.left>dots[i-1].left&&r.left<dots[i-1].right),'overlapping filter swatches');`)
					saveLocaleScreenshot(t, b, "planner-toolbar-"+language+"-"+theme+"-"+strconv.Itoa(width))
					b.Run(`el('#filter-board').click();assert(el('#color-picker').matches(':popover-open'),'filter opens');const box=el('#color-picker').getBoundingClientRect();assert(box.left>=0&&box.right<=innerWidth&&box.top>=0&&box.bottom<=innerHeight,'filter fits');`)
					b.Run(`el('#color-picker').hidePopover();
						assert(el('[data-view=list]').getAttribute('aria-pressed')===String(innerWidth<=760),'initial view');
						el('[data-view=list]').click();
						checkToolbar();
						assert(!document.querySelector('.column,.drag-handle') && document.querySelectorAll('.move-task').length===2,'flat list');
						const filters=['#filter-column','#filter-board'].map(s=>el(s).getBoundingClientRect());
						if(innerWidth===320){
							assert(filters[0].bottom+8===filters[1].top&&filters[0].left===filters[1].left&&filters[0].right===filters[1].right,'stacked filters share edges');
						}else{
							assert(filters[0].top===filters[1].top&&filters[0].right+8===filters[1].left,'aligned filters');
						}
						assert(document.documentElement.scrollWidth<=innerWidth,'list fits');
						const [first,second]=[...document.querySelectorAll('.ticket')].map(e=>e.getBoundingClientRect());
						assert(first.left===second.left&&first.right===second.right&&first.bottom<second.top,'one card per row');
						const move=el('.move-task');move.focus();move.click();await frame();
						assert(!el('#card-dialog').open && el('#move-picker').matches(':popover-open'),'move independent');
						const r=el('#move-picker').getBoundingClientRect();
						assert(r.left>=0&&r.right<=innerWidth&&r.top>=0&&r.bottom<=innerHeight,'move menu fits');
						assert(document.activeElement.dataset.destination==='0','current destination focused');`)
					saveLocaleScreenshot(t, b, "planner-list-"+language+"-"+theme+"-"+strconv.Itoa(width))
					b.Call("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "ArrowDown", "code": "ArrowDown", "windowsVirtualKeyCode": 40})
					b.Run(`assert(document.activeElement.dataset.destination==='1','keyboard destination');`)
					b.Escape()
					b.Run(`assert(!visible(el('#move-picker')),'escape hides move menu');
						el('#filter-column').selectedIndex=1;el('#filter-column').dispatchEvent(new Event('change',{bubbles:true}));
						el('#filter-board').click();el('[data-swatch=Gold]').click();
						assert(document.querySelectorAll('.ticket').length===1,'combined filters');
						el('#filter-column').selectedIndex=2;el('#filter-column').dispatchEvent(new Event('change',{bubbles:true}));
						assert(!document.querySelector('.ticket'),'column filter applies');
						el('[data-view=columns]').click();checkToolbar();
						assert(document.querySelectorAll('.column').length===3 && document.querySelectorAll('.ticket').length===1 && visible(el('[data-pick-column]')),'all columns with color filter');
						el('#clear-filters').click();
						assert(document.activeElement.id==='filter-board' && document.querySelectorAll('.ticket').length===2,'columns restores colors');
						el('[data-view=list]').click();
						assert(el('#filter-column').selectedIndex===2&&!document.querySelector('.ticket'),'list selection restored');
						el('#clear-filters').click();
						el('#filter-board').click();`)
					saveLocaleScreenshot(t, b, "planner-filter-picker-"+language+"-"+theme+"-"+strconv.Itoa(width))
					b.Run(`el('[data-swatch=Gold]').focus();`)
					b.Call("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "ArrowDown", "code": "ArrowDown", "windowsVirtualKeyCode": 40})
					b.Run(`assert(document.activeElement.dataset.swatch==='Cyan','filter four-column keyboard movement');`)
					b.Call("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "Escape", "code": "Escape", "windowsVirtualKeyCode": 27})
					b.Run(`assert(!el('#color-picker').matches(':popover-open'),'Escape dismisses filter');assert(document.activeElement.id==='filter-board','Escape returns focus');el('#filter-board').click();el('[data-swatch=Gold]').click();assert(document.querySelectorAll('.ticket').length===1&&el('.ticket').classList.contains('tone-gold'),'color filter');assert(document.querySelectorAll('#filter-board .color-dot').length===1 && !!document.querySelector('#filter-board .color-dot.tone-gold'),'active dot');const dot=el('#filter-board .color-dot').getBoundingClientRect(),filter=el('#filter-board').getBoundingClientRect();const range=document.createRange();range.selectNodeContents(el('#filter-board').lastChild);const label=range.getBoundingClientRect();assert(Math.abs(dot.top+dot.height/2-(label.top+label.height/2))<2,'filter circle/text centerlines');assert(dot.right<label.left&&label.right<filter.right,'filter circle beside label');assert(Math.abs(dot.top+dot.height/2-(filter.top+filter.height/2))<2,'filter content centered');assert(el('#new-card').textContent===(document.documentElement.lang==='hu'?'+ Új kártya':'+ New card'),'new card plus');assert(el('#filter-board').getAttribute('aria-label').includes(document.documentElement.lang==='hu'?'Arany':'Gold'),'localized selection');assert(document.activeElement.id==='filter-board','filter returns focus');el('[data-view=columns]').click();assert([...document.querySelectorAll('.column-count')].map(e=>e.textContent).join()==='1,0,0','filtered column counts');assert(document.documentElement.scrollWidth<=innerWidth,'board overflow');`)
					saveLocaleScreenshot(t, b, "planner-filter-"+language+"-"+theme+"-"+strconv.Itoa(width))
					b.Run(`el('#filter-board').click();assert(el('[data-swatch=Gold]').getAttribute('aria-pressed')==='true','selection retained');el('[data-swatch=Blue]').click();assert(document.querySelectorAll('.ticket').length===0,'no matching cards');assert(el('#board-total').textContent.includes('0')&&el('#board-total').textContent.includes('2'),'filtered total');el('#filter-board').click();el('.all-colors').click();assert(document.querySelectorAll('.ticket').length===2,'clear restores cards');assert(document.querySelectorAll('#filter-board .color-dot').length===3,'clearing restores palette');el('#new-card').click();window.composer=el('#quick-card');el('#quick-title').value='Keep draft';el('#quick-title').dispatchEvent(new Event('input',{bubbles:true}));el('#filter-board').click();el('[data-swatch=Gold]').click();assert(el('#quick-card')===composer&&el('#quick-title').value==='Keep draft','filter preserves composer draft');assert(el('#quick-card').closest('#planner-app'),'composer owned by app');window.confirm=()=>false;el('.sidebar a[href="/types"]').click();await frame();assert(el('#quick-card')===composer&&el('#quick-title').value==='Keep draft','canceled navigation preserves form');window.confirm=()=>true;el('.sidebar a[href="/types"]').click();await wait(()=>!!document.querySelector('#type-form'));assert(!document.querySelector('#quick-card,#color-picker'),'navigation removes board controls');el('.board-links a[href="/boards/'+ids[0]+'"]').click();await wait(()=>!!document.querySelector('#new-card'));assert(document.querySelectorAll('#quick-card').length===1&&el('#quick-card').hidden,'one hidden composer after return');assert(document.querySelectorAll('#color-picker').length===1,'one picker after return');el('#new-card').click();assert(el('#quick-title').value==='','new form is empty');el('[data-cancel-quick]').click();assert(el('#quick-card').hidden&&el('#quick-card').closest('#planner-app'),'cancel parks form inside app');assert(cspErrors.length===0,'production CSP');el('#clear-filters').click();sessionStorage.clear();`)
				}
			}
			// A real move changes board activity, so exercise it after the ordering checks.
			fail.Store(true)
			b.Run(`el('[data-view=list]').click();
				el('#filter-column').selectedIndex=1;el('#filter-column').dispatchEvent(new Event('change',{bubbles:true}));
				el('#filter-board').click();el('[data-swatch=Gold]').click();
				el('.move-task').click();el('[data-destination="1"]').click();
				await wait(()=>el('#feedback').textContent==='Save unavailable');
				assert(el('.move-task span').textContent===el('#filter-column').selectedOptions[0].textContent,'failed move stays put');`)
			fail.Store(false)
			b.Run(`el('.move-task').click();el('[data-destination="1"]').click();
				await wait(()=>!document.querySelector('.ticket'));
				assert(el('#feedback').textContent.includes('Gold task'),'filtered move confirmed');
				el('.board-links a[href="/boards/'+ids[1]+'"]').click();await wait(()=>el('#board-heading').textContent==='Board <1>');
				assert(el('#clear-filters').hidden,'other board independent');
				el('.board-links a[href="/boards/'+ids[0]+'"]').click();await wait(()=>el('#board-heading').textContent==='Board <0>');
				assert(el('#filter-column').selectedIndex===1&&!!el('#filter-board .tone-gold')&&!document.querySelector('.ticket'),'filters restored');
				el('#clear-filters').click();
				assert([...document.querySelectorAll('.ticket-title')].map(e=>e.textContent).join()==='Teal task,Gold task','move persisted in column order');
				el('#new-card').click();el('#quick-title').value='Draft';el('[data-view=columns]').click();el('[data-view=list]').click();
				assert(el('#quick-title').value==='Draft'&&!el('#quick-target').hidden,'switch keeps composer');
				el('[data-cancel-quick]').click();
				el('.tone-gold .move-task').click();el('[data-destination="0"]').click();
				await wait(()=>el('.tone-gold .move-task span').textContent===el('.tone-teal .move-task span').textContent);
				assert(cspErrors.length===0,'move CSP');`)
			// A failed pin stays retryable; a stale pin requires a fresh overview.
			b.Run(`el('[data-view=columns]').click();el('.sidebar a[href="/boards"]').click();await wait(()=>!!document.querySelector('#boards-list'));`)
			fail.Store(true)
			b.Run(`el('[data-pin="'+ids[0]+'"]').click();await wait(()=>el('#feedback').textContent==='Save unavailable');assert(el('[data-pin="'+ids[0]+'"]').getAttribute('aria-pressed')==='false','failed pin unchanged');assert(!el('[data-pin="'+ids[0]+'"]').disabled,'pin retry enabled');`)
			fail.Store(false)
			current, err := s.Board(t.Context(), owner, boards[0].ID)
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.Change(t.Context(), owner, current.ID, store.Change{Kind: "rename_board", Revision: current.Revision, Name: current.Name})
			if err != nil {
				t.Fatal(err)
			}
			b.Run(`el('[data-pin="'+ids[0]+'"]').click();await wait(()=>!el('#reload-current').hidden);assert(el('[data-pin="'+ids[0]+'"]').getAttribute('aria-pressed')==='false','stale pin unchanged');el('#reload-current').click();await wait(()=>el('#reload-current').hidden);el('[data-pin="'+ids[0]+'"]').click();await wait(()=>el('[data-pin="'+ids[0]+'"]').getAttribute('aria-pressed')==='true');assert(el('.board-tile').dataset.board===ids[0],'pin retry uses fresh activity');el('.board-tile h2 a').click();await wait(()=>!!document.querySelector('#new-card'));el('#filter-board').click();el('[data-swatch=Gold]').click();el('#new-card').click();el('#quick-title').value='Saved while filtering';el('#quick-form').requestSubmit();await wait(()=>el('#quick-card').hidden);assert(document.querySelectorAll('.ticket').length===1,'new slate card stays filtered');el('#filter-board').click();el('.all-colors').click();assert(document.querySelectorAll('.ticket').length===3,'hidden new card saved');assert(el('#quick-card').closest('#planner-app'),'saved form stays inside app');el('.sidebar a[href="/boards"]').click();await wait(()=>!!document.querySelector('#boards-list'));assert(!document.querySelector('#quick-card,#color-picker'),'saved controls removed on navigation');el('.board-tile h2 a').click();await wait(()=>!!document.querySelector('#new-card'));el('#new-card').click();el('#quick-title').value='Second card';el('#quick-form').requestSubmit();await wait(()=>el('#quick-card').hidden);assert(document.querySelectorAll('.ticket').length===4,'repeated creation works');assert(document.querySelectorAll('#quick-card').length===1,'no duplicate composers');assert(cspErrors.length===0,'final CSP');`)
			b.Run(`el('[data-view=list]').click();
				el('#filter-column').selectedIndex=3;el('#filter-column').dispatchEvent(new Event('change',{bubbles:true}));
				el('#filter-board').click();el('[data-swatch=Blue]').click();el('#new-card').click();
				assert(el('#quick-column').value===el('#filter-column').value,'new card targets filtered column');
				el('#quick-title').value='Blue task';el('#quick-form').requestSubmit();
				await wait(()=>el('#quick-card').hidden);
				assert(el('.ticket.tone-blue .ticket-title').textContent==='Blue task','list creation matches both filters');
				assert(cspErrors.length===0,'list CSP');`)
			b.AssertNoErrors()
		})
	}
}
