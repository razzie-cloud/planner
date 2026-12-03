//go:build ignore

// From the parent checkout: cd notes && CHROMIUM_EXECUTABLE_PATH=/usr/bin/brave go run ../planner/tests/mockups.go
// Reuse the existing Notes CDP harness; no browser test framework is installed.
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/razzie-cloud/notes/tests/browser"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() { browser.Main(run) }
func run() {
	root := filepath.Join(filepath.Dir(browser.Root()), "planner")
	server := httptest.NewServer(http.FileServer(http.Dir(root)))
	defer server.Close()
	var mu sync.Mutex
	var bad []string
	requests := 0
	var fail atomic.Bool
	for _, theme := range []string{"light", "dark"} {
		func() {
			prefix := ""
			if theme == "dark" {
				prefix = "dark/"
			}
			base := server.URL + "/docs/mockups/" + prefix
			b := browser.Start(func(r browser.Request) browser.Response {
				if strings.HasPrefix(r.URL, "chrome-extension://") {
					return browser.Response{Status: 204}
				}
				mu.Lock()
				requests++
				if !strings.HasPrefix(r.URL, server.URL+"/") || r.Method != "GET" || r.PostData != "" || (strings.Contains(r.URL, "sentinel") || strings.Contains(r.URL, "updated.html?")) {
					bad = append(bad, r.Method+" "+r.URL)
				}
				mu.Unlock()
				if !strings.HasPrefix(r.URL, server.URL+"/") {
					return browser.Response{Status: 403}
				}
				if fail.Load() && strings.Contains(r.URL, "fragments/updated.html") {
					return browser.Response{Status: 503, Type: "text/plain", Body: []byte("Intentional fixture failure")}
				}
				res, err := server.Client().Get(r.URL)
				check(err)
				defer res.Body.Close()
				data, err := io.ReadAll(res.Body)
				check(err)
				if res.StatusCode != 200 {
					mu.Lock()
					bad = append(bad, fmt.Sprint(res.StatusCode)+" "+r.URL)
					mu.Unlock()
				}
				return browser.Response{Status: res.StatusCode, Type: res.Header.Get("Content-Type"), Body: data}
			})
			defer b.Close()
			b.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `window.cspErrors=[];window.consoleErrors=[];addEventListener('securitypolicyviolation',e=>cspErrors.push(e.violatedDirective));const oldError=console.error;console.error=(...args)=>{consoleErrors.push(args.join(' '));oldError(...args)};`})
			for _, width := range []int{320, 390, 768, 1440} {
				b.Viewport(width, 1000)
				for _, page := range []string{"index.html", "boards.html", "board-types.html", "boards.html?empty=1"} {
					b.Navigate(base + page)
					b.Run(`await wait(()=>document.body.dataset.ready==='true');assert(document.querySelectorAll('h1').length===1,'one heading');assert(document.documentElement.scrollWidth<=innerWidth,'page overflow');assert([...document.images].every(i=>i.complete&&i.naturalWidth),'loaded assets');assert(visible(el('.account-link')),'account on mobile');assert(document.querySelectorAll('[aria-current=page]').length===1,'selected navigation');assert(cspErrors.length===0&&consoleErrors.length===0,'browser/CSP errors');`)

					if page == "boards.html" {
						b.Run(`assert(!document.querySelector('#board-dialog'),'no board modal');assert([...document.querySelectorAll('.mini-columns li span')].map(e=>e.textContent).join('|').includes('Backlog|To do|In progress|Done'),'named column previews');el('#new-board').click();assert(visible(el('#board-create')),'inline board creator');assert(el('#board-create').scrollWidth<=el('#board-create').clientWidth,'board creator overflow');el('[data-close-board]').click();`)
					}
					if page == "index.html" {
						b.Run(`assert(!document.querySelector('#move-dialog'),'no move modal');assert(document.querySelectorAll('.column-add').length===4,'one add action per column');assert(!document.querySelector('.ticket select,.ticket-id'),'compact cards');el('#new-card').click();assert(visible(el('#quick-card'))&&!document.querySelector('dialog[open]'),'inline composer');el('[data-cancel-quick]').click();el('[data-color="1"]').click();await frame();assert(el('#color-picker').matches(':popover-open'),'color popup');assert(document.querySelectorAll('[data-swatch]').length===6,'six swatches');const r=el('#color-picker').getBoundingClientRect();assert(r.left>=0&&r.right<=innerWidth&&r.top>=0&&r.bottom<=innerHeight,'popup stays in viewport');el('#color-picker').hidePopover();`)
					}
					if width == 390 || width == 1440 {
						shot(b, root, prefix, strings.ReplaceAll(strings.TrimSuffix(page, ".html"), ".html?empty=1", "-empty"), width)
					}
				}
			}
			b.Viewport(1440, 1000)
			b.Navigate(base + "board-types.html")
			b.Run(`el('#type-name').value='Writing pipeline';el('#type-description').value='# A clear path\n\nUse **bold**, *italics*, and [a link](https://example.invalid/).\n\n- Capture\n- Refine';el('#type-description').dispatchEvent(new Event('input',{bubbles:true}));el('.markdown-field details').open=true;assert(el('#type-description-preview strong').textContent==='bold','Markdown bold');assert(document.querySelectorAll('h1').length===1,'one h1 after Markdown');el('#add-column').click();el('.column-row:last-child input').value='Publish';el('#add-column').click();el('.column-row:last-child input').value='Review';el('#add-column').click();el('.column-row:last-child input').value='Research';el('.column-row:last-child [data-pick-type]').click();el('[data-place-type="4"]').click();assert(document.querySelectorAll('.column-row')[4].querySelector('input').value==='Research','type click-place ordering');el('.column-row:last-child [data-column-remove]').click();el('#add-column').click();el('.column-row:last-child input').value='Archive';const row=el('.column-row:last-child'),before=el('.column-row:nth-child(2)'),dataTransfer=new DataTransfer();row.querySelector('[data-pick-type]').dispatchEvent(new DragEvent('dragstart',{bubbles:true,dataTransfer}));before.dispatchEvent(new DragEvent('dragover',{bubbles:true,dataTransfer,clientY:before.getBoundingClientRect().top+1}));before.dispatchEvent(new DragEvent('drop',{bubbles:true,dataTransfer}));assert(document.querySelectorAll('.column-row')[1].querySelector('input').value==='Archive','type drag ordering');`)
			shot(b, root, prefix, "type-editor", 1440)
			b.Viewport(390, 1000)
			shot(b, root, prefix, "type-editor", 390)
			b.Viewport(1440, 1000)
			b.Run(`el('.column-row [data-pick-type]').click();el('[data-place-type="2"]').focus();`)
			b.Escape()
			b.Run(`assert(!document.querySelector('.place-type'),'Escape cancels type placement');assert(document.activeElement.matches('[data-pick-type]'),'type Escape returns focus');`)
			b.Run(`el('#type-form').requestSubmit();await wait(()=>document.querySelectorAll('.type-card').length===4);assert(el('.type-card:last-child .column-chips').children.length===6,'six custom columns');el('.type-card:last-child [data-use-type]').click();assert(visible(el('#board-create'))&&!document.querySelector('dialog[open]'),'inline creation from type');assert(el('#board-type-preview strong').textContent==='bold','type preview');el('#board-name').value='Editorial calendar';`)
			shot(b, root, prefix, "new-board", 1440)
			b.Viewport(390, 1000)
			shot(b, root, prefix, "new-board", 390)
			createBoard(b)
			b.Run(`await wait(()=>document.body.dataset.ready==='true'&&!!document.querySelector('#board-heading')&&el('#board-heading').textContent==='Editorial calendar');assert(document.querySelectorAll('.column').length===6,'new custom board');assert(document.querySelectorAll('.ticket').length===0,'new board empty');el('[data-add="4"]').click();el('#quick-title').value='Outline the first article';el('.quick-details').open=true;el('#quick-description').value='## A useful card\n\n**Keep this detail**\n\n- One\n- Two';el('#quick-description').dispatchEvent(new Event('input',{bubbles:true}));el('.quick-details .markdown-field details').open=true;assert(el('#quick-description-preview strong').textContent==='Keep this detail','inline Markdown preview');el('#quick-card').scrollIntoView({block:'center',inline:'center'});`)
			shot(b, root, prefix, "new-card", 390)
			b.Viewport(1440, 1000)
			shot(b, root, prefix, "new-card", 1440)
			fail.Store(true)
			b.Run(`el('#quick-form').requestSubmit();await wait(()=>el('#quick-feedback').textContent.includes('draft is still here'));assert(el('#quick-title').value==='Outline the first article','quick draft retained');assert(document.querySelectorAll('.ticket').length===0,'failure has no card mutation');`)
			fail.Store(false)
			b.Run(`consoleErrors=[];el('#quick-form').requestSubmit();await wait(()=>document.querySelectorAll('.ticket').length===1);assert(el('.ticket').closest('.column').dataset.column==='4','correct initial column');el('[data-edit]').click();assert(el('#card-dialog').open,'one detail editor');assert(el('#card-description').value.includes('Keep this detail'),'description preserved');el('#card-title').value='Refine the first article';el('#card-description').value='# Safe heading\n\n<img src=x onerror=alert(1)>\n\n[bad](javascript:alert(1))\n\n![image](https://example.invalid/sentinel.png)';el('#card-description').dispatchEvent(new Event('input',{bubbles:true}));assert(!document.querySelector('#card-description-preview img,#card-description-preview script,#card-description-preview a[href^="javascript:"]'),'safe Markdown');assert(document.querySelectorAll('h1').length===1,'safe heading');el('#card-description').value='**Keep this detail**';el('#card-description').dispatchEvent(new Event('input',{bubbles:true}));el('#card-description').closest('.markdown-field').querySelector('details').open=true;el('[data-color=editor]').click();el('[data-swatch=Violet]').click();assert(el('#card-form').dataset.color==='Violet','draft color chosen');assert(!el('#color-picker').matches(':popover-open'),'editor swatch closes');`)
			shot(b, root, prefix, "edit-card", 1440)
			b.Viewport(390, 1000)
			shot(b, root, prefix, "edit-card", 390)
			b.Run(`el('#card-form').requestSubmit();await wait(()=>!el('#card-dialog').open);assert(el('.ticket').classList.contains('tone-violet'),'edited color saved');el('[data-pick-card]').focus();`)
			enter(b)
			b.Run(`assert(visible(el('#placement-status'))&&!document.querySelector('dialog[open]'),'keyboard pickup without modal');el('[data-place-card="0"][data-before="end"]').focus();`)
			enter(b)
			b.Run(`await wait(()=>el('.ticket').closest('.column').dataset.column==='0');assert(document.activeElement.matches('[data-pick-card]'),'placement returns focus');el('[data-pick-card]').click();`)
			b.Escape()
			b.Run(`assert(!visible(el('#placement-status')),'Escape cancels pickup');el('[data-add="0"]').click();el('#quick-title').value='Collect a few references';el('#quick-form').requestSubmit();await wait(()=>document.querySelectorAll('.ticket').length===2);el('.ticket:last-of-type [data-pick-card]').click();const first=el('.ticket').dataset.card;el('[data-place-card="0"][data-before="'+first+'"]').click();await wait(()=>el('.ticket-title').textContent==='Collect a few references');window.themeURL=el('#theme-link').href;`)
			var themeURL string
			check(json.Unmarshal(b.Eval(`themeURL`), &themeURL))
			b.Navigate(themeURL)
			b.Run(`await wait(()=>document.body.dataset.ready==='true');assert(el('#board-heading').textContent==='Editorial calendar','theme board context');assert(el('.ticket-title').textContent==='Collect a few references','theme preserves order');`)
			b.Navigate(base + "index.html")
			b.Viewport(1440, 1000)
			b.Run(`await wait(()=>document.body.dataset.ready==='true');el('[data-color="1"]').click();`)
			shot(b, root, prefix, "color-picker", 1440)
			b.Viewport(390, 1000)
			shot(b, root, prefix, "color-picker", 390)
			fail.Store(true)
			b.Run(`el('[data-swatch=Blue]').click();await wait(()=>el('#feedback').textContent.includes('previous color'));assert(el('[data-card="1"]').classList.contains('tone-gold'),'color failure unchanged');assert(el('#color-picker').matches(':popover-open'),'retry keeps swatches');`)
			fail.Store(false)
			b.Run(`consoleErrors=[];el('[data-swatch=Blue]').click();await wait(()=>el('[data-card="1"]').classList.contains('tone-blue'));assert(!el('#color-picker').matches(':popover-open'),'color success closes popup');assert(document.activeElement.matches('[data-color="1"]'),'color focus restored');el('[data-color="1"]').click();`)
			b.Escape()
			b.Run(`assert(!el('#color-picker').matches(':popover-open'),'Escape dismisses popup');assert(document.activeElement.matches('[data-color="1"]'),'Escape returns to circle');el('[data-pick-card="1"]').click();`)
			shot(b, root, prefix, "move-card", 390)
			b.Viewport(1440, 1000)
			shot(b, root, prefix, "move-card", 1440)
			fail.Store(true)
			b.Run(`el('[data-place-card="2"][data-before="5"]').click();await wait(()=>el('#feedback').textContent.includes('Nothing moved'));assert(el('[data-card="1"]').closest('.column').dataset.column==='0','move failure unchanged');assert(visible(el('#placement-status')),'move retry remains available');`)
			fail.Store(false)
			b.Run(`consoleErrors=[];el('[data-place-card="2"][data-before="5"]').click();await wait(()=>el('[data-column="2"] .ticket').dataset.card==='1');assert(!visible(el('#placement-status')),'successful placement ends pickup');`)
			nativeDrag(b)
			b.Run(`await wait(()=>el('[data-card="2"]').closest('.column').dataset.column==='3');assert(el('[data-column="3"] .ticket:last-child').dataset.card==='2','native card drag appends');const source=el('[data-pick-column="3"]'),target=el('[data-column="0"]'),dataTransfer=new DataTransfer();source.dispatchEvent(new DragEvent('dragstart',{bubbles:true,dataTransfer}));target.dispatchEvent(new DragEvent('dragover',{bubbles:true,dataTransfer,clientX:target.getBoundingClientRect().left+1}));target.dispatchEvent(new DragEvent('drop',{bubbles:true,dataTransfer}));await wait(()=>el('[data-column="0"] h2').textContent==='Done');assert(el('[data-column="0"] [data-card="2"]')&&el('[data-column="0"] [data-card="6"]'),'column drag keeps its cards');assert(el('[data-card="1"]').closest('.column').querySelector('h2').textContent==='In progress','other cards keep their column');el('[data-pick-column="0"]').click();el('[data-place-column="4"]').click();await wait(()=>el('[data-column="3"] h2').textContent==='Done');assert(el('[data-column="3"] [data-card="2"]'),'click-place column keeps cards');el('#new-card').click();el('#quick-title').value='   ';el('#quick-form').requestSubmit();assert(!el('#quick-title').checkValidity(),'whitespace validation');el('[data-cancel-quick]').click();assert(cspErrors.length===0&&consoleErrors.length===0,'interaction errors');`)
			b.Run(`el('[data-add="0"]').click();el('#quick-title').value='Retained draft';el('#quick-description').value='Keep this while moving a column';`)
			nativeColumnDrag(b)
			b.Run(`await wait(()=>el('[data-column="0"] h2').textContent==='Done');assert(el('#quick-title').value==='Retained draft','column drag preserves draft');assert(el('#quick-card').closest('.column').querySelector('h2').textContent==='Backlog','composer stays with its column');el('[data-cancel-quick]').click();assert(cspErrors.length===0&&consoleErrors.length===0,'native column errors');`)
			b.Navigate(base + "boards.html?empty=1")
			b.Run(`await wait(()=>document.body.dataset.ready==='true');assert(visible(el('#boards-empty')),'first-use state');el('[data-create-board]').click();assert(el('#board-type').value==='kanban','sensible default');el('#board-type').value='simple';el('#board-type').dispatchEvent(new Event('change',{bubbles:true}));el('#board-name').value='A fresh start';`)
			createBoard(b)
			b.Run(`await wait(()=>document.body.dataset.ready==='true'&&!!document.querySelector('#board-heading')&&el('#board-heading').textContent==='A fresh start');assert(document.querySelectorAll('.column').length===3,'simple type');assert(new URL(location.href).searchParams.get('empty')==='1','first-use context retained');`)
			b.AssertNoErrors()
			fmt.Println("PASS", theme, "16 layouts, inline creation, named previews, swatch popovers, card/column dragging, click placement, drafts and retry")
		}()
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bad) > 0 {
		panic(strings.Join(bad, "\n"))
	}
	fmt.Printf("PASS %d local GETs without submitted draft values\n", requests)
}
func enter(b *browser.Browser) {
	for _, event := range []string{"keyDown", "keyUp"} {
		b.Call("Input.dispatchKeyEvent", map[string]any{"type": event, "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13, "text": "\r"})
	}
}
func shot(b *browser.Browser, root, prefix, name string, width int) {
	b.Run(`if(!document.querySelector('dialog[open]'))window.scrollTo(0,0);await frame();await Promise.all(document.getAnimations().map(a=>a.finished.catch(()=>{})));`)
	var result struct {
		Data string `json:"data"`
	}
	options := map[string]any{"format": "png", "captureBeyondViewport": false}
	if string(b.Eval(`!!document.querySelector('dialog[open]')`)) == "false" {
		var metrics struct {
			Size struct{ Height float64 } `json:"cssContentSize"`
		}
		check(json.Unmarshal(b.Call("Page.getLayoutMetrics", nil), &metrics))
		options["captureBeyondViewport"] = true
		options["clip"] = map[string]any{"x": 0, "y": 0, "width": width, "height": metrics.Size.Height, "scale": 1}
	}
	check(json.Unmarshal(b.Call("Page.captureScreenshot", options), &result))
	data, err := base64.StdEncoding.DecodeString(result.Data)
	check(err)
	suffix := "desktop"
	if width < 700 {
		suffix = "mobile"
	}
	check(os.WriteFile(filepath.Join(root, "docs/mockups", prefix, name+"-"+suffix+".png"), data, 0644))
}

// Page creation navigates; wait through CDP rather than evaluating the old document.
func createBoard(b *browser.Browser) {
	b.Run(`setTimeout(()=>el('#board-form').requestSubmit(),50);`)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var result struct {
			FrameTree struct {
				Frame struct {
					URL string `json:"url"`
				} `json:"frame"`
			} `json:"frameTree"`
		}
		check(json.Unmarshal(b.Call("Page.getFrameTree", nil), &result))
		if strings.Contains(result.FrameTree.Frame.URL, "index.html?board=") || strings.Contains(result.FrameTree.Frame.URL, "index.html?empty=1&board=") {
			b.Navigate(result.FrameTree.Frame.URL)
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	panic("new board did not open")
}

func nativeDrag(b *browser.Browser) {
	var p struct{ X1, Y1, X2, Y2 float64 }
	check(json.Unmarshal(b.Eval(`(()=>{const a=document.querySelector('[data-card="2"] .drag-handle').getBoundingClientRect(),b=document.querySelector('[data-column="3"]').getBoundingClientRect();return {X1:a.x+a.width/2,Y1:a.y+a.height/2,X2:b.x+b.width/2,Y2:b.bottom-60}})()`), &p))
	b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": p.X1, "y": p.Y1})
	b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mousePressed", "x": p.X1, "y": p.Y1, "button": "left", "buttons": 1, "clickCount": 1})
	for i := 1; i <= 12; i++ {
		t := float64(i) / 12
		b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": p.X1 + (p.X2-p.X1)*t, "y": p.Y1 + (p.Y2-p.Y1)*t, "button": "left", "buttons": 1})
	}
	b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mouseReleased", "x": p.X2, "y": p.Y2, "button": "left", "buttons": 0, "clickCount": 1})
}

func nativeColumnDrag(b *browser.Browser) {
	b.Run(`el('[data-pick-column="3"]').scrollIntoView({block:"center",inline:"nearest"});await frame();`)
	var p struct{ X1, Y1, X2, Y2 float64 }
	check(json.Unmarshal(b.Eval(`(()=>{const a=document.querySelector('[data-pick-column="3"]').getBoundingClientRect(),b=document.querySelector('[data-column="0"]').getBoundingClientRect();return {X1:a.x+a.width/2,Y1:a.y+a.height/2,X2:b.x+60,Y2:b.y+25}})()`), &p))
	b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": p.X1, "y": p.Y1})
	b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mousePressed", "x": p.X1, "y": p.Y1, "button": "left", "buttons": 1, "clickCount": 1})
	for i := 1; i <= 12; i++ {
		t := float64(i) / 12
		b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": p.X1 + (p.X2-p.X1)*t, "y": p.Y1 + (p.Y2-p.Y1)*t, "button": "left", "buttons": 1})
	}
	b.Call("Input.dispatchMouseEvent", map[string]any{"type": "mouseReleased", "x": p.X2, "y": p.Y2, "button": "left", "buttons": 0, "clickCount": 1})
}
