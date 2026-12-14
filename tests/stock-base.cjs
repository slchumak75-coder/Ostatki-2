const {JSDOM}=require('jsdom');
const fs=require('node:fs');
const assert=require('node:assert/strict');

const dom=new JSDOM(fs.readFileSync('internal/server/web/index.html','utf8'),{url:'http://app.test',runScripts:'outside-only',pretendToBeVisual:true});
const w=dom.window,d=w.document,calls=[];
w.scrollTo=()=>{};
w.setInterval=()=>1;
const items=[
  {
    excelRow:8,sku:'001',barcode:'0460001234567',warehouse:'Склад Мир',group:'Кабели',name:'Кабель медный силовой 3х2,5',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:10,
  },
  {
    excelRow:9,sku:'OTHER-1',barcode:'0460007654321',warehouse:'Склад Мир',group:'Кабели',name:'Кабель другой компании',closingStock:0,
    supplier:'ООО Другой поставщик',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:10,
  },
  {
    excelRow:10,sku:'MISSING-PIPE',barcode:'0460009990001',warehouse:'Склад Мир',group:'Трубы',name:'Труба медная гофрированная 20 мм',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:20,
  },
  {
    excelRow:11,sku:'NO-MATCH',barcode:'0460001111111',warehouse:'Склад Мир',group:'Ключи',name:'Совсем другое название без текстового совпадения',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:20,
  },
  {
    excelRow:12,sku:'STOCKED',barcode:'0460008888888',warehouse:'Склад Мир',group:'Кабели',name:'Товар с ненулевым остатком',closingStock:3,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:10,
  },
  {
    excelRow:13,sku:'IN-BASE',barcode:'0460007654321',warehouse:'Склад Мир',group:'Кабели',name:'Товар с наличием в базе',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:10,
  },
  {
    excelRow:14,sku:'UNHIGHLIGHTED',barcode:'0460000000014',warehouse:'Склад Мир',group:'Кабели',name:'Не выделено подсветкой заказа',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:10,
  },
  {
    excelRow:15,sku:' SKU-BASE-OUT ',barcode:'',warehouse:'Склад Мир',group:'Ключи',name:'Строка без штрихкода: артикул без наличия',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:20,
  },
  {
    excelRow:16,sku:'sku-base-in',barcode:'',warehouse:'Склад Мир',group:'Ключи',name:'Строка без штрихкода: артикул есть в наличии',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:20,
  },
  {
    excelRow:17,sku:'SKU-NOT-FOUND',barcode:'',warehouse:'Склад Мир',group:'Ключи',name:'Строка без штрихкода: артикула нет в базе',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:20,
  },
  {
    excelRow:18,sku:'',barcode:'',warehouse:'Склад Мир',group:'Ключи',name:'Строка без штрихкода и артикула',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:20,
  },
];
const report={fileName:'Тест.xlsx',items,periods:[],params:{},warehouses:[],groups:[],suppliers:[],totalItems:items.length,overstockItemsCount:0};
let activeCatalogFileName='previous-base.xlsx';
let activeCatalogSavedAt='2026-12-08T14:30:00Z';
const formattedBaseDate=()=>new Date(activeCatalogSavedAt).toLocaleString('ru-RU',{year:'numeric',month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',second:'2-digit'});
const catalog=[
  {id:1,name:'Кабель медный силовой 3х2,5',vendorCode:'001',barcode:'0460001234567',priceWholesale:10,warehouseAll:'0',available:false},
  {id:11,name:'Совпадение по артикулу 001 с наличием',vendorCode:' 001 ',barcode:'',priceWholesale:10,warehouseAll:'3',available:true},
  {id:12,name:'Артикул без наличия',vendorCode:'sku-base-out',barcode:'BASE-OUT-DB',priceWholesale:20,warehouseAll:'0',available:false},
  {id:13,name:'Артикул с наличием',vendorCode:' SKU-BASE-IN ',barcode:'',priceWholesale:20,warehouseAll:'3',available:true},
  {id:14,name:'Артикул без наличия',vendorCode:'SKU-BASE-OUT-ALT',barcode:'BASE-OUT-ALT',priceWholesale:23,warehouseAll:'4',available:true},
  {id:2,name:'Кабель медный силовой 3x2.5',vendorCode:'000-ALT',barcode:'0460007654321',priceWholesale:13.4,warehouseAll:'3',available:true},
  {id:3,name:'Кабель медный силовой 3х2,5',vendorCode:'000',barcode:'0460001234567',priceWholesale:9,warehouseAll:'0',available:false},
  {id:4,name:'Труба медная 20 мм',vendorCode:'ALT-PIPE',barcode:'0460000000004',priceWholesale:22,warehouseAll:'3',available:true},
  {id:20,name:'Труба медная гофрированная 20 мм',vendorCode:'NO-MATCH-PIPE',barcode:'0460009990001',priceWholesale:20,warehouseAll:'0',available:false},
  {id:5,name:'Кабель медный силовой 3х2,5',vendorCode:'ALT-02',barcode:'0460000000005',priceWholesale:13,warehouseAll:'3',available:true},
  {id:6,name:'Кабель медный силовой 3х2,5',vendorCode:'ALT-03',barcode:'0460000000006',priceWholesale:14,warehouseAll:'3',available:true},
  {id:7,name:'Кабель медный силовой 3х2,5',vendorCode:'ALT-04',barcode:'0460000000007',priceWholesale:15,warehouseAll:'3',available:true},
  {id:8,name:'Кабель медный силовой 3х2,5',vendorCode:'ALT-05',barcode:'0460000000008',priceWholesale:16,warehouseAll:'3',available:true},
  {id:9,name:'Кабель медный силовой 3х2,5',vendorCode:'ALT-06',barcode:'0460000000009',priceWholesale:17,warehouseAll:'3',available:true},
];
w.fetch=async(path,options={})=>{
  calls.push({path,options});
  if(path==='api/stock-base/status')return {ok:true,json:async()=>({loaded:true,fileName:activeCatalogFileName,savedAt:activeCatalogSavedAt})};
  if(path==='api/stock-base/catalog')return {ok:true,json:async()=>({items:catalog,fileName:activeCatalogFileName,savedAt:activeCatalogSavedAt})};
  if(path==='api/stock-base/upload'){
    assert.equal(options.method,'POST');
    assert.ok(options.body instanceof w.FormData,'base upload uses browser multipart form data');
    activeCatalogFileName=options.body.get('file').name;
    activeCatalogSavedAt='2026-12-08T14:31:00Z';
    return {ok:true,json:async()=>({items:catalog.length,fileName:activeCatalogFileName,savedAt:activeCatalogSavedAt})};
  }
  if(path==='api/stock-base/replace'){
    const request=JSON.parse(options.body),replacement=catalog.find(item=>item.id===request.catalogId);
    assert.ok(replacement,`catalog item ${request.catalogId} exists`);
    const updated={...report,items:report.items.map(item=>item.excelRow===request.excelRow?{...item,name:replacement.name,sku:replacement.vendorCode,barcode:replacement.barcode,purchasePrice:replacement.priceWholesale}:item)};
    return {ok:true,json:async()=>({report:updated,stockBaseReplacements:{[request.excelRow]:true}})};
  }
  if(path==='api/params'){
    const params=JSON.parse(options.body);
    report.params=params;
    return {ok:true,json:async()=>({report:{...report,params}})};
  }
  if(path==='api/properties')return {ok:true,json:async()=>({properties:{},markStocks:{},nomenclature:{}})};
  if(path==='api/column-widths')return {ok:true,json:async()=>({widths:{}})};
  if(path==='api/state')return {ok:true,json:async()=>({report})};
  return {ok:true,json:async()=>({})};
};
const source=fs.readFileSync('internal/server/web/app.js','utf8').replace('  bootstrap();',`  window.__stockBase={state,indexReportItems,toggleStockBaseMode,uploadStockBaseFile,prepareStockBaseCatalog,stockBaseSuggestions,stockBaseNameCandidates,stockNameSignature,stockNameScore,showStockBasePopover,positionStockBasePopover,replaceWithStockBaseProduct,reconcileStockBaseAgainstReport,scheduleStockBaseReconciliation,scheduleStockBaseReconciliationForHighlights,refreshStockBasePresentation,syncStockSearchControls,collectParamsFromUI};bootstrap();`);
w.eval(source);
const wait=()=>new Promise(resolve=>setTimeout(resolve,60));

(async()=>{
  try{
    await wait();
    const {state,indexReportItems,toggleStockBaseMode,prepareStockBaseCatalog,reconcileStockBaseAgainstReport,scheduleStockBaseReconciliation,scheduleStockBaseReconciliationForHighlights,stockBaseSuggestions,stockBaseNameCandidates,stockNameSignature,stockNameScore,showStockBasePopover,positionStockBasePopover,replaceWithStockBaseProduct,refreshStockBasePresentation,syncStockSearchControls,collectParamsFromUI}=w.__stockBase;
    const waitForReconcile=async()=>{
      const deadline=Date.now()+3000;
      while(state.stockBaseReconciling){if(Date.now()>deadline)throw new Error('Timed out waiting for stock-base reconciliation');await new Promise(resolve=>setTimeout(resolve,10));}
    };
    const baseButton=d.getElementById('btnStockBaseMode');
    const otherButton=d.getElementById('btnStockSearchMode');
    const uploadButton=d.getElementById('btnUploadStockBase');
    assert.equal(d.getElementById('inpStockBaseSuggestionCount').value,'5','the best-analogs setting defaults to five');
    assert.equal(state.stockBaseSuggestionCount,5);
    assert.equal(collectParamsFromUI().stockBaseSuggestionCount,5,'the default count is included in calculation parameters');
    const comparisonScopeSelect=d.getElementById('selStockBaseComparisonScope');
    assert.equal(comparisonScopeSelect.value,'1','the stock-base comparison defaults to all items');
    assert.equal(state.stockBaseComparisonScope,1);
    assert.equal(collectParamsFromUI().stockBaseComparisonScope,1,'the comparison scope is included in saved configuration');
    assert.deepEqual([...comparisonScopeSelect.options].map(option=>option.textContent.trim()),['1 — Все позиции','2 — Только подсвеченные','3 — Подсвеченные + остаток 0'],'configuration offers the three requested comparison scopes');
    comparisonScopeSelect.value='2';comparisonScopeSelect.dispatchEvent(new w.Event('change',{bubbles:true}));
    assert.equal(state.stockBaseComparisonScope,2,'changing the configuration updates the active comparison scope');
    await new Promise(resolve=>setTimeout(resolve,160));
    assert.equal(report.params.stockBaseComparisonScope,2,'the selected comparison scope is sent to the server for automatic persistence');
    comparisonScopeSelect.value='1';comparisonScopeSelect.dispatchEvent(new w.Event('change',{bubbles:true}));
    await new Promise(resolve=>setTimeout(resolve,160));
    assert.equal(report.params.stockBaseComparisonScope,1,'scope 1 can be restored through the configuration control');
    assert.equal(baseButton.textContent,'База');
    assert.equal(baseButton.previousElementSibling.classList.contains('stock-search-mode-wrap'),true,'the hint button and close control stay grouped together');
    assert.equal(baseButton.previousElementSibling.firstElementChild,otherButton,'«База» sits to the right of the «Другой склад» group');
    assert.equal(uploadButton.parentElement,d.getElementById('loadMenu'),'the base-upload control lives in the Load dropdown');
    assert.equal(uploadButton.textContent,'Загрузить базу','the upload action keeps its label after a base is saved');
    assert.match(uploadButton.title,/previous-base\.xlsx/,'the loaded base filename is available in the button tooltip');
    const baseStatus=d.getElementById('stockBaseStatus');
    assert.equal(baseStatus.previousElementSibling.id,'safetyStatus','the separate base status follows the saved-reference status');
    assert.equal(baseStatus.textContent,`База сохранена • ${formattedBaseDate()}`,'the saved base status includes its persisted date');
    assert.ok(baseStatus.classList.contains('stock-base-status-saved'));
    assert.equal(uploadButton.classList.contains('stock-base-loaded'),false,'the upload button no longer carries the loaded state');
    state.stockBaseUploading=true;syncStockSearchControls();
    assert.equal(uploadButton.textContent,'Загрузить базу','the upload label remains constant while the file is transferring');
    assert.equal(baseStatus.textContent,'Загрузка базы…','transfer progress is shown in the separate header status');
    state.stockBaseUploading=false;syncStockSearchControls();
    assert.equal(baseStatus.textContent,`База сохранена • ${formattedBaseDate()}`);
    const modeControls=d.querySelector('.stock-mode-controls');
    assert.ok(modeControls,'warehouse mode controls remain a shared semantic group');
    assert.equal(d.querySelector('.stock-mode-switch'),null,'the old joined mode switch is removed');
    assert.equal(d.getElementById('stockBaseFileInput').accept.includes('.xlsx'),true);
    const css=fs.readFileSync('internal/server/web/styles.css','utf8');
    assert.match(css,/#stockBaseStatus\s*\{[^}]*font:inherit[^}]*color:inherit/,'base status inherits the same font and color as the saved-workbook line');
    assert.match(css,/\.stock-base-option\s*\{[^}]*display:flex/,'replacement details share one horizontal row');
    assert.match(css,/\.stock-base-option-name\s*\{[^}]*white-space:nowrap/,'long product names do not wrap inside a replacement row');
    assert.match(css,/\.stock-base-option-name\s*\{[^}]*flex:1 1 45%/,'long product names expand into unused width when metadata is short');
    assert.match(css,/\.stock-base-option\s+small\s*\{[^}]*flex:0 1 auto/,'metadata keeps its natural width and shrinks before needlessly truncating the product name');
    const appJs=fs.readFileSync('internal/server/web/app.js','utf8');
    assert.match(appJs,/const STOCK_POPOVER_HIDE_DELAY_MS=333/,'the replacement popover remains for about one third of a second after the pointer leaves');
    assert.match(appJs,/const STOCK_BASE_RECONCILE_DEBOUNCE_MS=1000/,'background comparison waits for one second of quiet before rerunning');
    assert.match(css,/\.tabs-bar-left\s*\{[^}]*flex-wrap:\s*wrap/s,'toolbar controls wrap instead of overlapping at narrow widths');
    assert.match(css,/\.stock-mode-controls\s*\{[^}]*gap:\s*6px/s,'warehouse mode buttons are visually separated');
    assert.match(css,/\.stock-base-active\s*>\s*#btnStockBaseMode::after\s*\{[^}]*content:\s*"✓"/,'active comparison mode displays a visible checkmark on the «База» button');

    await toggleStockBaseMode();
    assert.equal(state.stockBaseMode,true);
    assert.ok(modeControls.classList.contains('stock-base-active'),'turning on base comparison activates its visible checkmark state');
    assert.ok(otherButton.disabled,'the warehouse hint mode is disabled while base mode is active');
    assert.ok(state.stockBaseByBarcode.has('0460001234567'),'catalog barcodes are indexed exactly');
    assert.ok(state.stockBaseByArticle.has('SKU-BASE-OUT'),'base vendor_code values are indexed as articles');
    assert.equal(state.stockBaseRecords[0].barcode,'0460001234567','catalog rows retain their barcode');
    state.highlightedOrderRows=new Set([8]);
    assert.equal(await reconcileStockBaseAgainstReport(),true,'the complete ТД Комплект assortment reconciles');
    assert.deepEqual([...state.stockBaseUnavailableRows].sort((a,b)=>a-b),[8,10,11,12,14,15,17],'barcode misses and article-only misses without stock are marked, regardless of order highlight or statement stock');
    refreshStockBasePresentation();
    assert.ok(!state.stockBaseUnavailableRows.has(9),'rows from other suppliers are never compared');
    assert.ok(state.stockBaseUnavailableRows.has(12),'rows with nonzero statement stock are also compared');
    assert.ok(!state.stockBaseUnavailableRows.has(13),'an exact barcode available in the base is accepted');
    assert.ok(state.stockBaseUnavailableRows.has(14),'unhighlighted ТД Комплект rows are included');
    assert.ok(state.stockBaseUnavailableRows.has(8),'an existing barcode remains authoritative even if the article alone matches an available base row');
    assert.ok(state.stockBaseUnavailableRows.has(15),'a blank statement barcode falls back to a normalized article match');
    assert.ok(!state.stockBaseUnavailableRows.has(16),'a blank statement barcode is accepted when the article is in stock in the base');
    assert.ok(state.stockBaseUnavailableRows.has(17),'an article missing from the base is marked unavailable when the barcode is blank');
    assert.ok(!state.stockBaseUnavailableRows.has(18),'a row with neither barcode nor article is not guessed by name');
    assert.ok(state.stockBaseMatchCache.has('article:SKU-BASE-OUT'),'article-only stock results are cached under a namespaced article key');
    assert.ok(state.stockBaseMatchCache.has('article:SKU-BASE-IN'),'available article-only results use the same exact-key cache');
    const originalComparisonScope=state.stockBaseComparisonScope,originalScopeHighlights=new Set(state.highlightedOrderRows);
    state.highlightedOrderRows=new Set([10,12]);
    state.stockBaseComparisonScope=2;comparisonScopeSelect.value='2';state.stockBaseMatchCache.clear();
    assert.equal(await reconcileStockBaseAgainstReport(),true,'highlight-only comparison completes');
    assert.deepEqual([...state.stockBaseUnavailableRows].sort((a,b)=>a-b),[10,12],'scope 2 marks only highlighted ТД Комплект rows');
    assert.ok(!state.stockBaseMatchCache.has('barcode:0460001234567'),'scope 2 skips an unhighlighted zero-stock row');
    assert.ok(!state.stockBaseMatchCache.has('barcode:0460000000014'),'scope 2 skips other unhighlighted rows');
    assert.ok(state.stockBaseMatchCache.has('barcode:0460009990001'),'scope 2 checks the highlighted barcode');
    state.stockBaseComparisonScope=3;comparisonScopeSelect.value='3';state.stockBaseMatchCache.clear();
    assert.equal(await reconcileStockBaseAgainstReport(),true,'highlight-plus-zero-stock comparison completes');
    assert.deepEqual([...state.stockBaseUnavailableRows].sort((a,b)=>a-b),[8,10,11,12,14,15,17],'scope 3 includes highlighted rows plus unhighlighted zero-stock rows, including article-only matches');
    assert.ok(state.stockBaseMatchCache.has('barcode:0460007654321'),'scope 3 also checks an unhighlighted zero-stock row available in the base');
    state.stockBaseComparisonScope=originalComparisonScope;comparisonScopeSelect.value=String(originalComparisonScope);state.highlightedOrderRows=originalScopeHighlights;
    assert.equal(await reconcileStockBaseAgainstReport(),true,'the all-items scope is restored');
    const reconciledRows=new Set(state.stockBaseUnavailableRows),reconcileRevision=state.stockBaseReconcileRevision,originalIndexedReport=state.report;
    state.report={...originalIndexedReport,items:originalIndexedReport.items.map(item=>({...item,finalOrderQty:(Number(item.finalOrderQty)||0)+1}))};
    assert.equal(indexReportItems(state.report),false,'order-only report updates do not invalidate exact-key stock availability');
    assert.equal(state.stockBaseReconcileRevision,reconcileRevision,'indexing an order-only refresh does not restart the full base comparison');
    assert.deepEqual([...state.stockBaseUnavailableRows].sort((a,b)=>a-b),[...reconciledRows].sort((a,b)=>a-b),'order-only refreshes preserve the completed base results');
    state.report=originalIndexedReport;indexReportItems(state.report);
    const barcodeArticleChange={...originalIndexedReport,items:originalIndexedReport.items.map(item=>item.excelRow===8?{...item,sku:'DIFFERENT-ARTICLE'}:item)};
    assert.equal(indexReportItems(barcodeArticleChange),false,'changing an article does not affect comparison inputs while a statement barcode is present');
    const articleOnlyChange={...originalIndexedReport,items:originalIndexedReport.items.map(item=>item.excelRow===15?{...item,sku:'DIFFERENT-ARTICLE'}:item)};
    assert.equal(indexReportItems(articleOnlyChange),true,'changing the article invalidates comparison inputs when the statement barcode is blank');
    assert.equal(indexReportItems(originalIndexedReport),true,'restoring the original article also invalidates the article-only comparison input');
    const savedSetTimeout=w.setTimeout,savedClearTimeout=w.clearTimeout;let scheduledBaseRefresh=null;
    w.setTimeout=(callback,delay)=>{scheduledBaseRefresh={callback,delay};return 7654;};w.clearTimeout=()=>{};
    scheduleStockBaseReconciliation();
    assert.equal(scheduledBaseRefresh.delay,1000,'background comparison is debounced for one second');
    state.stockBaseComparisonScope=2;scheduleStockBaseReconciliationForHighlights();
    assert.equal(scheduledBaseRefresh.delay,0,'changes to highlighted rows immediately rescan highlighted-only scope');
    state.stockBaseComparisonScope=1;
    assert.equal(state.stockBaseReconciling,false,'a quiet background refresh does not flash the toolbar into the busy state');
    assert.equal(d.getElementById('btnStockBaseMode').textContent,'База','the comparison button stays stable while cached rows remain visible');
    assert.deepEqual([...state.stockBaseUnavailableRows].sort((a,b)=>a-b),[...reconciledRows].sort((a,b)=>a-b),'the last completed comparison stays in memory until the refreshed result is ready');
    w.setTimeout=savedSetTimeout;w.clearTimeout=savedClearTimeout;await scheduledBaseRefresh.callback();
    assert.deepEqual([...state.stockBaseUnavailableRows].sort((a,b)=>a-b),[...reconciledRows].sort((a,b)=>a-b),'the quiet refresh replaces cached results atomically');
    assert.ok(d.querySelector('#tableBody [data-stock-row="12"]').classList.contains('stock-base-unavailable'),'a nonzero-stock row is visibly included in the comparison');
    assert.ok(d.querySelector('#tableBody [data-stock-row="14"]').classList.contains('stock-base-unavailable'),'an unhighlighted row is visibly included in the comparison');
    assert.ok(state.stockBaseUnavailableRows.has(15),'article-only matches without base stock remain visibly unavailable');
    assert.ok(!state.stockBaseUnavailableRows.has(16),'article-only matches with available base stock remain accepted');
    assert.ok(state.stockBaseUnavailableRows.has(17),'missing article-only matches are reported as unavailable');
    assert.ok(!state.stockBaseUnavailableRows.has(18),'rows with neither barcode nor article are skipped rather than guessed by name');
    const originalReport=state.report,originalHighlights=new Set(state.highlightedOrderRows);
    const syntheticItems=Array.from({length:512},(_,index)=>({
      excelRow:1000+index,sku:`SYN-${index}`,barcode:`SYN-BAR-${index%32}`,name:`ЭкспериментальныйКлюч${index%32}`,
      closingStock:index%2?7:0,supplier:'ООО "ТД Комплект"',
    }));
    syntheticItems.push({excelRow:9999,sku:'OTHER',barcode:'SYN-OTHER',name:'Позиция другого поставщика',closingStock:0,supplier:'ООО Другой'});
    state.stockBaseMatchCache.clear();
    state.report={...originalReport,items:syntheticItems};
    state.highlightedOrderRows.clear();
    let reconciliationYielded=false;
    const uiTimer=setTimeout(()=>{reconciliationYielded=true;},0);
    assert.equal(await reconcileStockBaseAgainstReport(),true,'large catalog comparison completes');
    clearTimeout(uiTimer);
    assert.ok(reconciliationYielded,'long comparisons yield to the UI instead of blocking it');
    assert.equal(state.stockBaseUnavailableRows.size,512,'all ТД Комплект rows participate, independent of highlight and statement stock');
    assert.equal(state.stockBaseMatchCache.size,32,'exact barcode lookup results are cached by normalized barcode');
    state.report=originalReport;state.highlightedOrderRows=originalHighlights;
    assert.equal(await reconcileStockBaseAgainstReport(),true,'the original statement can be reconciled again');
    refreshStockBasePresentation();
    assert.ok(d.querySelector('.stock-mode-controls').classList.contains('stock-base-active'),'the warehouse hint mode indicates that base comparison is active');
    const nameCell=d.querySelector('#tableBody [data-stock-row="8"]');
    assert.ok(nameCell.classList.contains('stock-base-unavailable'),'unavailable nomenclature is highlighted for ТД Комплект');
    const pop=d.getElementById('warehouseStockPopover');
    const otherSupplierCell=d.querySelector('#tableBody [data-stock-row="9"]');
    assert.ok(otherSupplierCell,'the non-ТД Комплект statement row remains visible');
    assert.ok(!otherSupplierCell.classList.contains('stock-base-unavailable'),'other suppliers are excluded from base comparison');
    assert.ok(state.stockBaseUnavailableRows.has(11),'an exact barcode miss is unavailable even when no name analogue exists');
    otherSupplierCell.dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(pop.classList.contains('hidden'),'another supplier does not open the base popup');
    d.querySelector('#tableBody [data-stock-row="11"] [data-edit-name="11"]').dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(!pop.classList.contains('hidden'),'hovering a red unavailable row always opens the base popup');
    assert.equal(pop.dataset.placement,'below','base suggestions open below the red nomenclature when there is room');
    assert.ok(Number.parseFloat(pop.style.width)>=800,'the base popup uses the wider layout for one-line product details');
    assert.match(pop.textContent,/штрихкод 0460001111111 не найден в базе/i,'without an exact base barcode match, the report name is not used to guess analogues');
    assert.equal(pop.querySelectorAll('[data-stock-base-product]').length,0);
    const articleOnlyInput=d.querySelector('#tableBody [data-stock-row="15"] [data-edit-name="15"]');
    const articleOnlySource=stockBaseSuggestions(items.find(item=>item.excelRow===15));
    assert.equal(articleOnlySource.source?.id,12,'a statement row without a barcode resolves its source from the article column');
    assert.equal(articleOnlySource.source?.vendorCode,'sku-base-out');
    assert.equal(articleOnlySource.source?.barcode,'BASE-OUT-DB','the source found by article can carry both identifiers in the catalog');
    assert.equal(articleOnlySource.items.length,1);
    assert.equal(articleOnlySource.items[0].id,14,'analogue search continues against database records after resolving the source by article');
    assert.equal(articleOnlySource.items[0].vendorCode,'SKU-BASE-OUT-ALT');
    assert.equal(articleOnlySource.items[0].barcode,'BASE-OUT-ALT','the proposed database analogue carries both identifiers for replacement');
    articleOnlyInput.dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(pop.textContent.includes('Артикул без наличия'),'the replacement popup also identifies the exact article match');
    assert.ok(pop.querySelector('[data-stock-base-product="14"]'),'the database analogue with its barcode and article is offered for replacement');
    const defaultNameInput=d.querySelector('#tableBody [data-stock-row="8"] [data-edit-name="8"]');
    defaultNameInput.dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(!pop.classList.contains('hidden'),'hovering a red name input shows its base suggestions');
    assert.equal(pop.querySelectorAll('[data-stock-base-product]').length,5,'the default popup presents five best replacement options');
    assert.ok(pop.querySelector('table.stock-base-options'),'base suggestions use the same table-style popover as similar products');
    const positionProbe=d.createElement('div');
    positionStockBasePopover({getBoundingClientRect:()=>({left:20,right:220,top:100,bottom:124,width:200,height:24})},positionProbe);
    assert.equal(positionProbe.style.top,'124px','the base popup touches the red cell, leaving no dead strip for the pointer to cross');
    const savedPopoverSetTimeout=w.setTimeout,savedPopoverClearTimeout=w.clearTimeout;let popoverHideDelay=null,popoverHideCancelled=false,popoverHideScheduleCount=0;
    w.setTimeout=(callback,delay)=>{if(delay===333){popoverHideDelay=delay;popoverHideScheduleCount++;return 7301;}return savedPopoverSetTimeout(callback,delay);};
    w.clearTimeout=id=>{if(id===7301)popoverHideCancelled=true;else savedPopoverClearTimeout(id);};
    defaultNameInput.dispatchEvent(new w.MouseEvent('mouseout',{bubbles:true,relatedTarget:nameCell}));
    assert.equal(popoverHideDelay,null,'moving from the input within the red cell does not start the hide delay');
    nameCell.dispatchEvent(new w.MouseEvent('mouseout',{bubbles:true,relatedTarget:otherSupplierCell}));
    assert.equal(popoverHideDelay,333,'the one-third-second hide delay starts when the pointer leaves the red cell');
    otherSupplierCell.dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true,relatedTarget:nameCell}));
    assert.equal(popoverHideCancelled,false,'crossing a neighbouring table row does not cancel the hide delay');
    assert.ok(!pop.classList.contains('hidden'),'the popup stays available while the pointer crosses the neighbouring row');
    otherSupplierCell.dispatchEvent(new w.MouseEvent('mouseout',{bubbles:true,relatedTarget:d.body}));
    assert.equal(popoverHideScheduleCount,1,'moving across another cell does not restart the one-third-second deadline');
    assert.equal(popoverHideCancelled,false,'leaving the neighbouring cell does not clear the original deadline');
    pop.dispatchEvent(new w.MouseEvent('mouseenter'));
    assert.equal(popoverHideCancelled,true,'moving into the popup cancels the pending hide delay');
    w.setTimeout=savedPopoverSetTimeout;w.clearTimeout=savedPopoverClearTimeout;

    const percentInput=d.getElementById('stockSimilarityPercent');
    assert.match(percentInput.title,/штрихкоду.*артикулу/i,'the control explains barcode-first matching with an article fallback when the statement barcode is empty');
    const setPercent=value=>{percentInput.value=String(value);percentInput.dispatchEvent(new w.Event('input',{bubbles:true}));};
    assert.ok(state.stockBaseUnavailableRows.has(10),'exact stock availability is independent of the name threshold');
    state.stockSimilarityPercent=0;
    const allPipeMatches=stockBaseSuggestions(items[2]);
    assert.equal(stockBaseSuggestions(items[2]),allPipeMatches,'replacement candidates are calculated once and reused from memory for the same barcode/settings');
    assert.equal(allPipeMatches.items.length,1,'the one matching pipe candidate is identified');
    const pipeMatchScore=allPipeMatches.items[0].score;
    assert.ok(pipeMatchScore>0);
    state.stockSimilarityPercent=pipeMatchScore-1;
    const aboveThreshold=stockBaseSuggestions(items[2]);
    assert.notEqual(aboveThreshold,allPipeMatches,'changing the threshold builds a separate cached result');
    assert.equal(aboveThreshold.items.length,1,'a name analogue strictly above the threshold is offered');
    assert.equal(aboveThreshold.total,1);
    assert.equal(aboveThreshold.items[0].score,pipeMatchScore);
    setPercent(pipeMatchScore-1);
    await waitForReconcile();
    assert.ok(state.stockBaseUnavailableRows.has(10),'lowering the threshold does not alter exact barcode availability');
    const fuzzyCell=d.querySelector('#tableBody [data-stock-row="10"]');
    fuzzyCell.querySelector('[data-edit-name="10"]').dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(!pop.classList.contains('hidden'),'a fuzzy name analogue appears below the configured threshold');
    assert.equal(pop.querySelectorAll('[data-stock-base-product]').length,1);
    setPercent(pipeMatchScore);
    await waitForReconcile();
    assert.ok(state.stockBaseUnavailableRows.has(10),'a name threshold change cannot override a missing exact barcode');
    d.querySelector('#tableBody [data-stock-row="10"] [data-edit-name="10"]').dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(!pop.classList.contains('hidden'),'a red row still opens its popup when the only analogue equals the threshold');
    assert.match(pop.textContent,new RegExp(`совпадений выше порога ${pipeMatchScore}% не найдено`,'i'),'below-threshold candidates are explained but never selectable');
    assert.equal(pop.querySelectorAll('[data-stock-base-product]').length,0,'below-threshold candidates are never selectable');
    setPercent(80);
    await waitForReconcile();

    const originalSimilarityPercent=state.stockSimilarityPercent,originalSuggestionCount=state.stockBaseSuggestionCount;
    const carabinerCatalog=[
      {id:100,name:'Карабин с вертлюгом тип А 30 мм (100 шт. в пакете) STARFIX',vendorCode:'SM-30-SOURCE',barcode:'4810992026294',warehouseAll:'0',available:false},
      {id:101,name:'Карабин с вертлюгом тип А 100 мм (25 шт. в пакете) STARFIX',vendorCode:'SM-100',barcode:'4810992083341',warehouseAll:'5',available:true},
      {id:102,name:'Карабин с вертлюгом тип А 120 мм (25 шт. в пакете) STARFIX',vendorCode:'SM-120',barcode:'4810992083358',warehouseAll:'10 дней',available:true},
      {id:103,name:'Карабин с вертлюгом тип А 30 мм (100 шт. в пакете) STARFIX',vendorCode:'SM-30',barcode:'4810992083280',warehouseAll:'10 дней',available:true},
      {id:104,name:'Карабин с вертлюгом тип А 40 мм (100 шт. в пакете) STARFIX',vendorCode:'SM-40',barcode:'4810992083297',warehouseAll:'2',available:true},
      {id:105,name:'Карабин с вертлюгом тип А 50 мм (100 шт. в пакете) STARFIX',vendorCode:'SM-50',barcode:'4810992083303',warehouseAll:'3',available:true},
    ];
    prepareStockBaseCatalog(carabinerCatalog);
    state.stockSimilarityPercent=50;
    const carabinerSuggestions=stockBaseSuggestions({barcode:'4810992026294',name:'Название из ведомости не участвует'}).items;
    assert.equal(carabinerSuggestions.length,5,'all carabiner sizes remain available as lower-scoring alternatives at 50%');
    assert.equal(carabinerSuggestions[0].id,103,'the exact 30 mm carabiner ranks above other sizes');
    assert.ok(carabinerSuggestions[0].score>carabinerSuggestions[1].score,'dimension match has a higher percentage than other sizes');
    assert.ok(carabinerSuggestions.every((candidate,index)=>index===0||carabinerSuggestions[index-1].score>=candidate.score),'stock-base suggestions are sorted by descending match percentage');

    const screwQuery={excelRow:21,barcode:'4810992026294',name:'Саморез мет 3,5*25',supplier:'ООО ТД Комплект'};
    const screwProductName='Саморез 3.5х25 мм для монтажа ГКЛ к металлу, фосфат';
    const screwCatalog=[
      {id:201,name:`${screwProductName} (1000 шт в карт. уп.) STARFIX`,vendorCode:'SMC2-96507-1000',barcode:'4810992026294',warehouseAll:'0',available:false},
      {id:202,name:`${screwProductName} (200 шт в пластиковой таре) STARFIX`,vendorCode:'SMC2-96507-200',barcode:'4810992026478',warehouseAll:'12',available:true},
      {id:203,name:`${screwProductName} (100 шт в зип-локе) STARFIX`,vendorCode:'SMC2-96507-100',barcode:'4810992026690',warehouseAll:'8',available:true},
      {id:204,name:`${screwProductName} (5 кг) STARFIX`,vendorCode:'SMV1-96507-5',barcode:'4810992026195',warehouseAll:'4',available:true},
      {id:205,name:`${screwProductName} (2.5 кг в пластиковом ведре) STARFIX`,vendorCode:'SMV1-96507-2.5',barcode:'4810992026584',warehouseAll:'2',available:true},
    ];
    prepareStockBaseCatalog(screwCatalog);
    state.stockSimilarityPercent=65;
    state.stockBaseSuggestionCount=6;
    const screwSuggestions=stockBaseSuggestions(screwQuery);
    assert.equal(screwSuggestions.source?.id,201,'the report barcode resolves the full STARFIX 3.5×25 product from the stock base');
    assert.equal(screwSuggestions.source?.name,screwCatalog[0].name,'the source name comes from the matched base row, not the statement');
    const unrelatedNameSuggestions=stockBaseSuggestions({...screwQuery,name:'Номенклатура из ведомости не должна влиять на подбор'});
    assert.equal(unrelatedNameSuggestions.source?.id,201);
    assert.deepEqual([...unrelatedNameSuggestions.items].map(candidate=>candidate.id).sort(),[...screwSuggestions.items].map(candidate=>candidate.id).sort(),'analogue selection is invariant to the statement description');
    const barcodeMissSuggestions=stockBaseSuggestions({...screwQuery,barcode:'0000000000000',sku:'SMC2-96507-1000',name:screwCatalog[0].name});
    assert.equal(barcodeMissSuggestions.source,null,'a nonempty statement barcode remains authoritative and does not fall back to a matching article');
    assert.equal(barcodeMissSuggestions.total,0);
    const articleFallbackSuggestions=stockBaseSuggestions({...screwQuery,barcode:'',sku:' SMC2-96507-1000 ',name:'Описание в ведомости не влияет на точный поиск'});
    assert.equal(articleFallbackSuggestions.source?.id,201,'when the statement barcode is empty, exact normalized vendorCode matching locates the source');
    assert.deepEqual(articleFallbackSuggestions.items.map(candidate=>candidate.id),screwSuggestions.items.map(candidate=>candidate.id),'article-only rows see the analogues of their exact base source');
    assert.equal(stockBaseSuggestions({...screwQuery,barcode:'',sku:'UNKNOWN-SKU'}).source,null,'an absent article match stays unresolved');
    const screwTargetSignature=screwSuggestions.source.signature;
    const screwFirstAnalogue=state.stockBaseRecords.find(candidate=>candidate.id===202);
    assert.ok(stockNameScore(screwTargetSignature,screwFirstAnalogue.signature)>65,'the matched base name clears the required 65% threshold against other base rows');
    assert.deepEqual([...screwSuggestions.items].map(candidate=>candidate.barcode).sort(),['4810992026478','4810992026690','4810992026195','4810992026584'].sort(),'all requested in-stock pack variants appear as analogues at 65%');
    assert.equal(screwSuggestions.total,4);
    assert.ok(screwSuggestions.items.every(candidate=>candidate.score>65));
    state.rowMap.set(21,screwQuery);
    state.stockBaseUnavailableRows.add(21);
    const screwAnchor=d.createElement('td');
    screwAnchor.dataset.stockRow='21';
    screwAnchor.classList.add('stock-base-unavailable');
    screwAnchor.getBoundingClientRect=()=>({left:500,right:720,top:60,bottom:84,width:220,height:24});
    d.body.appendChild(screwAnchor);
    showStockBasePopover(screwAnchor);
    assert.ok(!pop.classList.contains('hidden'),'the barcode row opens its matching stock-base suggestions');
    assert.ok(pop.textContent.includes(screwCatalog[0].name),'the popup shows the matched base item as the comparison source');
    assert.ok(!pop.textContent.includes(screwQuery.name),'the report description is not used as the comparison query');
    assert.equal(pop.dataset.placement,'below');
    assert.ok(Number.parseFloat(pop.style.width)>=800);
    assert.equal(pop.querySelectorAll('[data-stock-base-product]').length,4);
    for(const barcode of ['4810992026478','4810992026690','4810992026195','4810992026584'])assert.ok(pop.textContent.includes(barcode),`the popup contains analogue barcode ${barcode}`);
    screwAnchor.getBoundingClientRect=()=>({left:500,right:720,top:690,bottom:714,width:220,height:24});
    showStockBasePopover(screwAnchor);
    assert.equal(pop.dataset.placement,'above','the popup flips above the red row when there is not enough room below');
    screwAnchor.remove();state.rowMap.delete(21);state.stockBaseUnavailableRows.delete(21);pop.classList.add('hidden');pop.setAttribute('aria-hidden','true');
    prepareStockBaseCatalog(catalog);
    state.stockSimilarityPercent=originalSimilarityPercent;
    state.stockBaseSuggestionCount=originalSuggestionCount;

    const suggestionCountInput=d.getElementById('inpStockBaseSuggestionCount');
    const allMainSuggestions=stockBaseSuggestions(items[0]);
    assert.equal(allMainSuggestions.total,6,'the total count includes matches beyond the display limit');
    assert.equal(allMainSuggestions.items.length,5,'the default setting shows five best analogues');
    prepareStockBaseCatalog([...catalog,
      {id:10,name:'Электрический кабельный',vendorCode:'PREFIX-ALT',barcode:'0460001234510',priceWholesale:19,warehouseAll:'4',available:true},
      {id:11,name:'Электр кабел',vendorCode:'PREFIX-SOURCE',barcode:'PREFIX-QUERY',priceWholesale:0,warehouseAll:'0',available:false},
    ]);
    assert.ok(stockBaseSuggestions({barcode:'PREFIX-QUERY',name:'Текст из ведомости не участвует'}).items.some(candidate=>candidate.id===10),'base-to-base prefix matches are indexed as possible analogues');
    prepareStockBaseCatalog(catalog);
    const paramsCallsBefore=calls.filter(call=>call.path==='api/params').length;
    const setSuggestionCount=async value=>{
      suggestionCountInput.value=String(value);
      suggestionCountInput.dispatchEvent(new w.Event('input',{bubbles:true}));
      suggestionCountInput.dispatchEvent(new w.Event('change',{bubbles:true}));
      await new Promise(resolve=>setTimeout(resolve,300));
    };
    await setSuggestionCount(2);
    assert.equal(state.stockBaseSuggestionCount,2);
    assert.equal(stockBaseSuggestions(items[0]).items.length,2,'the saved count limits visible analogues');
    const savedCount2=calls.filter(call=>call.path==='api/params').at(-1);
    assert.ok(savedCount2,'changing the best-analogs count is saved through the parameters endpoint');
    assert.equal(JSON.parse(savedCount2.options.body).stockBaseSuggestionCount,2);
    await setSuggestionCount(6);
    assert.equal(state.stockBaseSuggestionCount,6);
    assert.equal(stockBaseSuggestions(items[0]).items.length,6);
    assert.ok(calls.filter(call=>call.path==='api/params').length>=paramsCallsBefore+2);

    const currentOtherSupplierCell=d.querySelector('#tableBody [data-stock-row="9"]');
    currentOtherSupplierCell.querySelector('[data-edit-name="9"]').dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(pop.classList.contains('hidden'),'hovering another supplier never opens base suggestions');
    const currentNameCell=d.querySelector('#tableBody [data-stock-row="8"]');
    const input=currentNameCell.querySelector('[data-edit-name="8"]');
    input.dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(!pop.classList.contains('hidden'),'hover opens the base comparison suggestions');
    assert.match(pop.textContent,/Нет в наличии по базе/);
    assert.match(pop.textContent,/Всего 6 вариантов/,'the option count is the total number of matches');
    assert.match(pop.textContent,/Показаны 6 лучших/);
    const choices=[...pop.querySelectorAll('[data-stock-base-product]')];
    assert.equal(choices.length,6,'the configured limit controls how many best analogues are rendered');
    const replacement=choices.find(button=>Number(button.dataset.stockBaseProduct)===2);
    assert.ok(replacement,'the available replacement is suggested while zero-stock matches are excluded');
    replacement.click();
    await wait();
    await waitForReconcile();
    assert.equal(calls.filter(call=>call.path==='api/stock-base/replace').length,1);
    assert.equal(state.rowMap.get(8).name,'Кабель медный силовой 3x2.5');
    assert.equal(state.rowMap.get(8).sku,'000-ALT');
    assert.equal(state.rowMap.get(8).barcode,'0460007654321','replacement updates the barcode to the selected catalog item');
    assert.equal(state.rowMap.get(8).purchasePrice,13.4);
    const replacementMark=d.querySelector('#tableBody [data-stock-row="8"] .stock-base-replaced-mark');
    assert.ok(replacementMark,'successful replacement adds a visible checkmark to nomenclature');
    assert.equal(replacementMark.textContent,'✓','only the checkmark is shown; no replacement text is appended');
    assert.ok(!d.querySelector('#tableBody [data-stock-row="8"]').classList.contains('stock-base-unavailable'),'matched in-stock replacement is no longer red');
    assert.ok(state.hasUnsavedChanges,'replacement marks the statement as modified');

    baseButton.click();
    assert.equal(state.stockBaseMode,false);
    assert.ok(!d.querySelector('.stock-mode-controls').classList.contains('stock-base-active'),'turning off base comparison removes the visible checkmark state');
    const checkedNameInput=d.querySelector('#tableBody [data-stock-row="8"] [data-edit-name="8"]');
    checkedNameInput.dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(!pop.classList.contains('hidden'),'hovering a checked replacement still opens its alternatives after comparison mode is switched off');
    assert.match(pop.textContent,/Подобрать другой товар/,'the checked row offers an explicit way to choose another analogue');
    const anotherChoice=pop.querySelector('[data-stock-base-product]');
    assert.ok(anotherChoice,'alternative selection remains available from the checked nomenclature');
    const anotherChoiceId=Number(anotherChoice.dataset.stockBaseProduct);
    await replaceWithStockBaseProduct(8,anotherChoiceId,anotherChoice);
    assert.equal(calls.filter(call=>call.path==='api/stock-base/replace').length,2,'a checked item can be replaced again without re-enabling comparison mode');
    assert.equal(state.rowMap.get(8).barcode,catalog.find(item=>item.id===anotherChoiceId).barcode);

    prepareStockBaseCatalog(catalog.map(item=>({...item,barcode:''})));
    await toggleStockBaseMode();
    assert.equal(state.stockBaseMode,true,'a catalog without barcode columns still allows base comparison mode');
    assert.match(d.getElementById('toast').textContent,/в базе нет заполненных штрихкодов.*без штрихкода сверяются по артикулу, если он указан/i,'the interface explains the article fallback when the catalog has no barcodes');
    baseButton.click();

    const selectedFile=new w.File(['XLSX'], 'custom.xlsx', {type:'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'});
    await w.__stockBase.uploadStockBaseFile(selectedFile);
    const uploadCall=calls.find(call=>call.path==='api/stock-base/upload');
    assert.ok(uploadCall,'selecting a custom base reaches the upload endpoint');
    assert.equal(uploadCall.options.body.get('file').name,'custom.xlsx');
    assert.equal(state.stockBaseFileName,'custom.xlsx');
    assert.equal(state.stockBaseSavedAt,activeCatalogSavedAt,'upload response carries the saved base date into UI state');
    assert.equal(state.stockBaseRecords.length,0,'the previous client-side catalog is discarded after upload');
    assert.equal(state.stockBaseByArticle.size,0,'the article index is cleared with the previous catalog');
    assert.match(d.getElementById('toast').textContent,/custom\.xlsx.*ТД Комплект/);
    assert.equal(uploadButton.textContent,'Загрузить базу','successful upload does not replace the button label');
    assert.equal(baseStatus.textContent,`База сохранена • ${formattedBaseDate()}`,'upload confirmation includes its date outside the menu item');
    assert.match(uploadButton.title,/custom\.xlsx/);

    await toggleStockBaseMode();
    assert.equal(state.stockBaseMode,true,'the existing «База» mode loads the newly uploaded catalog');
    const activeUpload=new w.File(['XLSX'], 'updated.xlsx', {type:'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'});
    await w.__stockBase.uploadStockBaseFile(activeUpload);
    assert.equal(state.stockBaseMode,true,'replacing the base while comparison is active refreshes that mode');
    assert.equal(state.stockBaseFileName,'updated.xlsx');
    assert.equal(state.stockBaseRecords.length,catalog.length);
    console.log('Stock-base UI and upload tests passed');
  }catch(error){
    console.error(error);
    process.exitCode=1;
  }finally{dom.window.close();}
})();
