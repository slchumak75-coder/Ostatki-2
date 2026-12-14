const {JSDOM}=require('jsdom');
const fs=require('node:fs'),assert=require('node:assert/strict');
const dom=new JSDOM(fs.readFileSync('internal/server/web/index.html','utf8'),{url:'http://app.test',runScripts:'outside-only',pretendToBeVisual:true});
const w=dom.window,d=w.document,copied=[],skuWrites=[];
let clipboardWriteFails=false;
w.scrollTo=()=>{};w.setInterval=()=>1;
Object.defineProperty(w.navigator,'clipboard',{configurable:true,value:{writeText:async t=>{if(clipboardWriteFails)throw new Error('clipboard blocked');copied.push(t);}}});
const items=[
 {excelRow:8,sku:'ART-1',barcode:'0460001234567',name:'Товар',warehouse:'Мир',group:'Группа',supplier:'Поставщик',closingStock:0,sumSalesLast12M:5,salesSegment:3,purchasePrice:2,monthlySales:[],autoOrderQty:4,finalOrderQty:4},
 {excelRow:9,sku:'ART-2',barcode:'',name:'Товар 2',warehouse:'Мир',group:'Группа',supplier:'Поставщик',closingStock:7,sumSalesLast12M:5,salesSegment:3,purchasePrice:2,monthlySales:[],autoOrderQty:2,finalOrderQty:2},
];
const report={fileName:'Т.xlsx',items,params:{},periods:[],warehouses:[{warehouse:'Мир',totalItems:2,zeroStockItems:1,overstockItems:0,overstockCost:0}],suppliers:[{supplier:'Поставщик',warehouse:'Мир',totalItems:2,orderItems:2,totalOrderQty:6,totalOrderCost:12}],groups:[]};
w.fetch=async(path,options={})=>{
 if(path==='api/properties')return {ok:true,json:async()=>({properties:{},etalonLoaded:false})};
 if(path==='api/column-widths')return {ok:true,json:async()=>({widths:{}})};
 if(path==='api/orders/sent-marks')return {ok:true,json:async()=>({sent:[]})};
 if(path==='api/sku-override'){
  const request=JSON.parse(options.body);skuWrites.push(request);
  const item=items.find(it=>it.excelRow===request.excelRow);
  item.sku=request.sku;item.barcode=request.barcode;
  return {ok:true,json:async()=>({report:JSON.parse(JSON.stringify(report))})};
 }
 return {ok:true,json:async()=>({report})};
};
w.eval(fs.readFileSync('internal/server/web/app.js','utf8'));
const tick=(ms=90)=>new Promise(r=>setTimeout(r,ms));
function clipboardEvent(type,text=''){
 const event=new w.Event(type,{bubbles:true,cancelable:true});
 Object.defineProperty(event,'clipboardData',{value:{
  getData:kind=>kind==='text/plain'?text:'',
  setData:(kind,value)=>{if(kind==='text/plain')event.copiedText=value;},
 }});
 return event;
}
d.execCommand=command=>{
 if(command!=='copy')return false;
 const event=clipboardEvent('copy');
 d.dispatchEvent(event);
 const fallback=[...d.querySelectorAll('textarea')].at(-1)?.value;
 if(event.copiedText)copied.push(event.copiedText);else if(fallback)copied.push(fallback);
 return true;
};
(async()=>{try{
 await tick();await tick();
 // Ячейка артикула отображает два текстовых значения и доступна клавиатурой.
 const cell=d.querySelector('tr[data-row="8"] td.sku-cell');
 const copiedPair='ART-1\t0460001234567';
 assert.ok(cell,'ячейка артикула отрисована');
 assert.equal(cell.querySelector('.sku-main').textContent,'ART-1','артикул сверху');
 assert.equal(cell.querySelector('.sku-barcode').textContent,'0460001234567','штрихкод снизу');
 assert.equal(cell.getAttribute('tabindex'),'0','ячейка доступна с клавиатуры');
 const css=fs.readFileSync('internal/server/web/styles.css','utf8');
 assert.match(css,/\.sku-cell \.sku-main\s*\{\s*display: block;\s*font-size: 10\.5px;/,'артикул чуть мельче, верхнее поле');
 assert.match(css,/\.sku-cell \.sku-barcode\s*\{\s*display: block;\s*font-size: 8px;/,'штрихкод шрифтом как «Группа» (8px)');
 assert.match(css,/\*\s*\{[^}]*user-select:\s*text\s*!important;/s,'текст всего интерфейса можно выделять и копировать');
 assert.match(css,/\.sku-cell\s*\{[^}]*user-select:\s*text\s*!important;/s,'текст в ячейке артикула можно выделить');
 assert.match(css,/\.sku-cell \.sku-main\s*\{[^}]*cursor: text;/s,'курсор позволяет выделять текст, а не обещает копирование по клику');

 // Клик по ячейке только ставит фокус и не перезаписывает буфер.
 const row9=d.querySelector('tr[data-row="9"]');
 const row9Cell=row9.querySelector('.sku-cell');
 const copyPairButton=d.getElementById('btnCopySkuPair');
 const pastePairButton=d.getElementById('btnPasteSkuPair');
 assert.ok(copyPairButton&&pastePairButton,'явные кнопки переноса пары артикула и штрихкода');
 assert.equal(copyPairButton.disabled,true,'копирование недоступно до выбора ячейки');
 assert.equal(pastePairButton.disabled,true,'вставка недоступна до копирования пары');
 assert.ok(!row9.classList.contains('selected-row'));
 row9.querySelector('.sku-main').click();await tick();
 assert.equal(d.activeElement,row9Cell,'клик по ячейке артикула устанавливает фокус');
 assert.equal(copyPairButton.disabled,false,'после выбора ячейки доступно копирование');
 assert.deepEqual(copied,[],'клик по значению не копирует поверх уже подготовленного буфера');
 assert.ok(!row9.classList.contains('selected-row'),'клик по артикулу не выбирает строку');

 // Выделенный текст копируется как есть в любом месте интерфейса.
 const selection=w.getSelection();
 const selectNode=node=>{const range=d.createRange();range.selectNodeContents(node);selection.removeAllRanges();selection.addRange(range);};
 const visibleLabel=d.getElementById('brandVersion');
 selectNode(visibleLabel);
 const labelCopy=clipboardEvent('copy');
 d.dispatchEvent(labelCopy);
 assert.equal(labelCopy.defaultPrevented,true,'выделенный интерфейсный текст записывается в буфер');
 assert.equal(labelCopy.copiedText,visibleLabel.textContent,'копируется выделенный текст из любого элемента');
 selectNode(cell.querySelector('.sku-main'));
 const selectedSkuCopy=clipboardEvent('copy');
 cell.dispatchEvent(selectedSkuCopy);
 assert.equal(selectedSkuCopy.copiedText,copiedPair,'Ctrl+C внутри ячейки артикула копирует всю пару, даже если текст выделен');
 selection.removeAllRanges();

 // Ctrl+C на сфокусированной ячейке копирует пару; ведущие нули не теряются.
 cell.click();
 const copyKey=new w.KeyboardEvent('keydown',{key:'с',code:'KeyC',ctrlKey:true,bubbles:true,cancelable:true});
 cell.dispatchEvent(copyKey);await tick();
 assert.equal(copyKey.defaultPrevented,true,'Ctrl+C для ячейки перехвачен');
 assert.deepEqual(copied,[copiedPair],'Ctrl+C копирует артикул и штрихкод одной TSV-парой');
 const nativeCopy=clipboardEvent('copy');
 cell.dispatchEvent(nativeCopy);
 assert.equal(nativeCopy.defaultPrevented,true,'нативное событие copy поддерживает копирование пары');
 assert.equal(nativeCopy.copiedText,copiedPair);

 // Проверяем пользовательский сценарий целиком: скопировать, кликнуть другую ячейку, вставить.
 row9Cell.click();await tick();
 assert.deepEqual(copied,[copiedPair],'клик по ячейке назначения не затирает исходную пару');
 const pasteKey=new w.KeyboardEvent('keydown',{key:'м',code:'KeyV',ctrlKey:true,bubbles:true,cancelable:true});
 row9Cell.dispatchEvent(pasteKey);await tick(180);
 assert.equal(pasteKey.defaultPrevented,true,'Ctrl+V в ячейке обрабатывается программой даже без native paste на td');
 assert.deepEqual(skuWrites,[{workbookId:0,excelRow:9,sku:'ART-1',barcode:'0460001234567'}],'на сервер отправлена вся пара и номер строки назначения');
 assert.equal(items[1].sku,'ART-1','артикул обновлён в модели программы');
 assert.equal(items[1].barcode,'0460001234567','штрихкод обновлён в модели программы');
 assert.equal(d.querySelector('tr[data-row="9"] .sku-main').textContent,'ART-1','новый артикул сразу отрисован');
 assert.equal(d.querySelector('tr[data-row="9"] .sku-barcode').textContent,'0460001234567','новый штрихкод сразу отрисован');
 assert.match(d.getElementById('toast').textContent,/Артикул и штрихкод обновлены/);

 // Одиночное значение заменяет артикул, но не стирает штрихкод назначения.
 const singlePaste=clipboardEvent('paste','SINGLE-ART');
 d.querySelector('tr[data-row="9"] .sku-cell').dispatchEvent(singlePaste);await tick(180);
 assert.deepEqual(skuWrites[1],{workbookId:0,excelRow:9,sku:'SINGLE-ART',barcode:'0460001234567'});
 assert.equal(items[1].sku,'SINGLE-ART');
 assert.equal(items[1].barcode,'0460001234567');

 // Физические C/V-клавиши работают и при английской раскладке.
 const englishSourceCell=d.querySelector('tr[data-row="9"] .sku-cell');
 englishSourceCell.click();
 const englishCopyKey=new w.KeyboardEvent('keydown',{key:'c',code:'KeyC',ctrlKey:true,bubbles:true,cancelable:true});
 englishSourceCell.dispatchEvent(englishCopyKey);await tick(30);
 assert.equal(englishCopyKey.defaultPrevented,true,'Ctrl+C в английской раскладке перехвачен');
 assert.equal(copied.at(-1),'SINGLE-ART\t0460001234567');
 const englishTargetCell=d.querySelector('tr[data-row="8"] .sku-cell');
 englishTargetCell.click();
 const englishPasteKey=new w.KeyboardEvent('keydown',{key:'v',code:'KeyV',ctrlKey:true,bubbles:true,cancelable:true});
 englishTargetCell.dispatchEvent(englishPasteKey);await tick(180);
 assert.equal(englishPasteKey.defaultPrevented,true,'Ctrl+V в английской раскладке перехвачен');
 assert.deepEqual(skuWrites[2],{workbookId:0,excelRow:8,sku:'SINGLE-ART',barcode:'0460001234567'});
 assert.equal(items[0].sku,'SINGLE-ART','английский Ctrl+V обновляет модель данных');
 assert.equal(items[0].barcode,'0460001234567','английский Ctrl+V обновляет штрихкод');

 // Даже если Clipboard API запрещён WebView, execCommand копирует ячейку,
 // а внутренний Ctrl+V всё равно обновляет строку назначения.
 clipboardWriteFails=true;
 const latestRow9Cell=()=>d.querySelector('tr[data-row="9"] .sku-cell');
 latestRow9Cell().click();
 const fallbackCopyKey=new w.KeyboardEvent('keydown',{key:'с',code:'KeyC',ctrlKey:true,bubbles:true,cancelable:true});
 latestRow9Cell().dispatchEvent(fallbackCopyKey);await tick(30);
 const fallbackPair='SINGLE-ART\t0460001234567';
 assert.equal(copied.at(-1),fallbackPair,'резервное копирование через execCommand сохраняет пару');
 const row8Cell=d.querySelector('tr[data-row="8"] .sku-cell');
 row8Cell.click();
 const fallbackPasteKey=new w.KeyboardEvent('keydown',{key:'м',code:'KeyV',ctrlKey:true,bubbles:true,cancelable:true});
 row8Cell.dispatchEvent(fallbackPasteKey);await tick(180);
 assert.deepEqual(skuWrites[3],{workbookId:0,excelRow:8,sku:'SINGLE-ART',barcode:'0460001234567'});
 assert.equal(items[0].sku,'SINGLE-ART','резервная вставка переписывает артикул в данных программы');
 assert.equal(items[0].barcode,'0460001234567','резервная вставка переписывает штрихкод в данных программы');

 // Явные кнопки позволяют выполнить тот же перенос без горячих клавиш.
 const freshRow8Cell=()=>d.querySelector('tr[data-row="8"] .sku-cell');
 freshRow8Cell().click();
 assert.equal(copyPairButton.disabled,false,'кнопка копирования активна после выбора исходной ячейки');
 copyPairButton.click();await tick(30);
 assert.equal(pastePairButton.disabled,false,'после копирования активна кнопка вставки');
 assert.equal(copied.at(-1),'SINGLE-ART\t0460001234567','кнопка копирует и артикул, и штрихкод');
 latestRow9Cell().click();
 pastePairButton.click();await tick(180);
 assert.deepEqual(skuWrites[4],{workbookId:0,excelRow:9,sku:'SINGLE-ART',barcode:'0460001234567'});
 assert.equal(items[1].sku,'SINGLE-ART','кнопка вставки перезаписывает артикул в модели программы');
 assert.equal(items[1].barcode,'0460001234567','кнопка вставки перезаписывает штрихкод в модели программы');
 assert.match(d.getElementById('skuPairTransferStatus').textContent,/Данные программы обновлены/);

 // Б80: розовый овал нулей.
 assert.ok(css.includes('#itemsTable .qty-input.zero-order-hl { background: #fceff3;'),'бледно-розовый овал #fceff3');
 console.log('BATCH-80: selectable UI text, click-safe full SKU/barcode copy-paste, app data overwrite, pink zero oval: OK');
}catch(e){console.error(e);process.exitCode=1;}finally{w.close();}})();
