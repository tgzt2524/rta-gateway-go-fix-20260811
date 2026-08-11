package admin

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"rta-gateway/internal/config"
)

var (
	currentConfig *config.GatewayConfig
	debugRoutes   map[string]bool
	enableRoutes  map[string]bool
	exposureCfg   config.ExposureConfig
)

func Init(cfg *config.GatewayConfig) {
	currentConfig = cfg
	debugRoutes = make(map[string]bool)
	enableRoutes = make(map[string]bool)
	exposureCfg = cfg.Exposure
	for _, r := range cfg.Routes {
		debugRoutes[r.Name] = r.Debug
		enabled := true
		if r.Enabled != nil {
			enabled = *r.Enabled
		}
		enableRoutes[r.Name] = enabled
	}
	// 加载持久化的开关状态（覆盖配置文件默认值）
	loadEnableState()
	initDaily()
	// 恢复实时统计（防止重启清零）
	restoreRealtimeStats()
	// 启动定期持久化
	startStatsPersistLoop()
}

func SetDebug(name string, on bool) {
	if debugRoutes != nil {
		debugRoutes[name] = on
	}
}

func GetDebug(name string) (bool, bool) {
	if debugRoutes == nil {
		return false, false
	}
	v, ok := debugRoutes[name]
	return v, ok
}

func SetEnabled(name string, on bool) {
	if enableRoutes != nil {
		enableRoutes[name] = on
		saveEnableState()
	}
}

func GetEnabled(name string) (bool, bool) {
	if enableRoutes == nil {
		return false, false
	}
	v, ok := enableRoutes[name]
	return v, ok
}

var enableFile = "/opt/rta-gateway/enable_state.json"

func saveEnableState() {
	data, _ := json.Marshal(enableRoutes)
	os.WriteFile(enableFile, data, 0644)
}

func loadEnableState() {
	data, err := os.ReadFile(enableFile)
	if err != nil {
		return
	}
	var saved map[string]bool
	if json.Unmarshal(data, &saved) == nil {
		for k, v := range saved {
			enableRoutes[k] = v
		}
		log.Printf("enable: loaded state from %s", enableFile)
	}
}

func Handler() http.Handler {
	mux := http.NewServeMux()

	// API
	mux.HandleFunc("/api/stats", apiStats)
	mux.HandleFunc("/api/routes", apiRoutes)
	mux.HandleFunc("/api/daily-stats", apiDailyStats)
	mux.HandleFunc("/api/cumul-stats", apiCumulStats)
	mux.HandleFunc("/api/debug", apiDebug)
	mux.HandleFunc("/api/enable", apiEnable)
	mux.HandleFunc("/api/reset", apiReset)
	mux.HandleFunc("/api/exposure", apiExposure)
	mux.HandleFunc("/api/click-stats", apiClickStats)

	// 主页
	mux.HandleFunc("/", dashboard)

	return mux
}

func apiStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(AllStats())
}

func apiDailyStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(GetDailyStats())
}

func apiCumulStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(GetCumulStats())
}

func apiRoutes(w http.ResponseWriter, r *http.Request) {
	type RouteInfo struct {
		Name      string `json:"name"`
		Path      string `json:"path"`
		Customer  string `json:"customer"`
		TimeoutMs int    `json:"timeout_ms"`
		MaxQPS    int    `json:"max_qps"`
		Debug     bool   `json:"debug"`
		TestMode  bool   `json:"test_mode"`
		Enabled   bool   `json:"enabled"`
	}

	routes := make([]RouteInfo, 0)
	for _, r := range currentConfig.Routes {
		debug := r.Debug
		if v, ok := debugRoutes[r.Name]; ok {
			debug = v
		}
		enabled := true
		if r.Enabled != nil {
			enabled = *r.Enabled
		}
		if v, ok := enableRoutes[r.Name]; ok {
			enabled = v
		}
		routes = append(routes, RouteInfo{
			Name:      r.Name,
			Path:      r.ChannelPath,
			Customer:  r.CustomerURL,
			TimeoutMs: r.TimeoutMs,
			MaxQPS:    r.MaxQPS,
			Debug:     debug,
			TestMode:  r.TestMode,
			Enabled:   enabled,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(routes)
}

func apiDebug(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "POST only", 405)
		return
	}
	var req struct {
		Name  string `json:"name"`
		Debug bool   `json:"debug"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	SetDebug(req.Name, req.Debug)
	w.Write([]byte(`{"ok":true}`))
}

func apiEnable(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "POST only", 405)
		return
	}
	var req struct {
		Name    string `json:"name"`
		Enabled bool   `json:"enabled"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	SetEnabled(req.Name, req.Enabled)
	w.Write([]byte(`{"ok":true}`))
}

func apiReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "POST only", 405)
		return
	}
	// reset per-route stats
	mu.Lock()
	perRoute = make(map[string]*Stats)
	*global = Stats{MinLatencyMs: 999999}
	startTime = time.Now()
	mu.Unlock()
	w.Write([]byte(`{"ok":true}`))
}

func apiExposure(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == "GET" {
		clicks, supPv := GetSupplementStats()
		totalImp := clicks + supPv
		ctr := 0.0
		if totalImp > 0 {
			ctr = float64(clicks) / float64(totalImp) * 100
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"enabled":                exposureCfg.Enabled,
			"target_ctr":             exposureCfg.TargetCTR,
			"max_supplement_per_req": exposureCfg.MaxSupplementPerReq,
			"min_clicks_before_start":exposureCfg.MinClicksBeforeStart,
			"clicks":                 clicks,
			"supplement_pv":          supPv,
			"total_impressions":      totalImp,
			"current_ctr":            ctr,
		})
		return
	}
	if r.Method == "POST" {
		var req struct {
			Enabled               bool    `json:"enabled"`
			TargetCTR             float64 `json:"target_ctr"`
			MaxSupplementPerReq   int     `json:"max_supplement_per_req"`
			MinClicksBeforeStart  int     `json:"min_clicks_before_start"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		exposureCfg.Enabled = req.Enabled
		if req.TargetCTR > 0 {
			exposureCfg.TargetCTR = req.TargetCTR
		}
		if req.MaxSupplementPerReq > 0 {
			exposureCfg.MaxSupplementPerReq = req.MaxSupplementPerReq
		}
		if req.MinClicksBeforeStart > 0 {
			exposureCfg.MinClicksBeforeStart = req.MinClicksBeforeStart
		}
		log.Printf("[exposure] config updated: enabled=%v target_ctr=%.1f max=%d min_clicks=%d",
			exposureCfg.Enabled, exposureCfg.TargetCTR, exposureCfg.MaxSupplementPerReq, exposureCfg.MinClicksBeforeStart)
		w.Write([]byte(`{"ok":true}`))
		return
	}
	http.Error(w, "GET or POST", 405)
}

// GetExposureConfig 返回当前曝光配置（供handler包使用）
func GetExposureConfig() config.ExposureConfig {
	return exposureCfg
}

func apiClickStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ClickStats())
}

func dashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(dashboardHTML))
}

const dashboardHTML = `<!DOCTYPE html>
<html lang="zh">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>RTA Gateway 管理面板</title>
<style>
:root{--bg:#0a0f14;--card:#111820;--card2:#162028;--border:#1e2a35;--border2:#2a3a4a;--text:#d0d8de;--text2:#6b7d8a;--green:#00d4aa;--green2:#00b894;--yellow:#ffc048;--orange:#ff8c42;--red:#ff5c5c;--blue:#4a9eff;--purple:#a855f7}
*{margin:0;padding:0;box-sizing:border-box}
body{font:13px/1.6 -apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;background:var(--bg);color:var(--text);min-height:100vh}
.wrap{max-width:1200px;margin:0 auto;padding:20px}
.header{display:flex;align-items:center;justify-content:space-between;margin-bottom:24px}
.header h1{font-size:22px;font-weight:700;color:var(--green);display:flex;align-items:center;gap:10px}
.header .dot{width:8px;height:8px;border-radius:50%;background:var(--green);box-shadow:0 0 8px var(--green);animation:pulse 2s infinite}
@keyframes pulse{0%,100%{opacity:1}50%{opacity:.4}}
.header .meta{display:flex;align-items:center;gap:16px;font-size:12px;color:var(--text2)}
.header .meta span{display:flex;align-items:center;gap:4px}
.btn{border:1px solid var(--border2);background:var(--card2);color:var(--text);padding:6px 14px;border-radius:6px;cursor:pointer;font-size:12px;transition:all .15s}
.btn:hover{border-color:var(--green);color:var(--green)}
.btn-sm{padding:4px 10px;font-size:11px;border-radius:4px}
.btn-on{background:var(--green2);color:#0a0f14;border:1px solid var(--green2);font-weight:600}
.btn-on:hover{background:var(--green);color:#0a0f14}
.btn-off{background:var(--card2);color:var(--text2);border:1px solid var(--border2)}
.btn-danger{border-color:var(--red);color:var(--red)}
.btn-danger:hover{background:var(--red);color:#fff}
.section{margin-bottom:28px}
.section-title{font-size:13px;color:var(--text2);text-transform:uppercase;letter-spacing:1px;margin-bottom:12px;display:flex;align-items:center;gap:8px}
.section-title::before{content:'';width:3px;height:14px;background:var(--green);border-radius:2px}
.cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:10px}
.card{background:var(--card);border:1px solid var(--border);border-radius:10px;padding:14px 16px;position:relative;overflow:hidden;transition:border-color .2s}
.card:hover{border-color:var(--border2)}
.card .label{font-size:10px;color:var(--text2);text-transform:uppercase;letter-spacing:.5px;margin-bottom:6px}
.card .value{font-size:26px;font-weight:700;line-height:1}
.card .unit{font-size:13px;color:var(--text2);font-weight:400;margin-left:3px}
.card .sub{font-size:11px;color:var(--text2);margin-top:4px}
.card .bar{position:absolute;bottom:0;left:0;height:2px;background:var(--green);transition:width .5s}
.card-click .bar{background:var(--blue)}
.card-cb .bar{background:var(--purple)}
.card-err .bar{background:var(--red)}
.green{color:var(--green)}
.yellow{color:var(--yellow)}
.red{color:var(--red)}
.blue{color:var(--blue)}
.purple{color:var(--purple)}
.orange{color:var(--orange)}
.text2{color:var(--text2)}
table{width:100%;border-collapse:collapse;background:var(--card);border:1px solid var(--border);border-radius:10px;overflow:hidden}
th,td{padding:9px 14px;text-align:left;border-bottom:1px solid var(--border);font-size:12px}
th{background:var(--card2);color:var(--text2);font-weight:600;white-space:nowrap}
tr:last-child td{border-bottom:none}
tr:hover td{background:rgba(0,212,170,.03)}
.tag{display:inline-block;padding:2px 8px;border-radius:4px;font-size:11px;font-weight:600}
.tag-on{background:rgba(0,212,170,.15);color:var(--green)}
.tag-off{background:rgba(255,92,92,.1);color:var(--red)}
.tag-test{background:rgba(255,192,72,.15);color:var(--yellow)}
.tag-prod{background:rgba(74,158,255,.1);color:var(--blue)}
.badge{display:inline-flex;align-items:center;gap:4px;padding:2px 8px;border-radius:10px;font-size:11px}
.badge-ok{background:rgba(0,212,170,.12);color:var(--green)}
.badge-err{background:rgba(255,92,92,.1);color:var(--red)}
.badge-warn{background:rgba(255,192,72,.1);color:var(--yellow)}
.tabs{display:flex;gap:4px;margin-bottom:16px;background:var(--card);border:1px solid var(--border);border-radius:8px;padding:4px}
.tab{padding:8px 18px;border-radius:6px;cursor:pointer;font-size:12px;color:var(--text2);transition:all .15s}
.tab.active{background:var(--green2);color:#0a0f14;font-weight:600}
.tab:hover:not(.active){color:var(--text)}
.tab-content{display:none}
.tab-content.active{display:block}
.stat-row{display:flex;gap:24px;flex-wrap:wrap;align-items:center;margin-bottom:8px}
.stat-item{display:flex;align-items:center;gap:6px;font-size:12px}
.stat-item .lbl{color:var(--text2)}
.stat-item .val{font-weight:700}
.progress{width:100%;height:6px;background:var(--border);border-radius:3px;overflow:hidden;margin-top:6px}
.progress-fill{height:100%;border-radius:3px;transition:width .5s}
.empty{text-align:center;color:var(--text2);padding:24px;font-size:12px}
</style>
</head>
<body>
<div class="wrap">
  <div class="header">
    <h1><span class="dot"></span>RTA Gateway</h1>
    <div class="meta">
      <span id="uptime"></span>
      <span>·</span>
      <span id="time"></span>
      <button class="btn btn-sm" onclick="resetStats()">重置统计</button>
    </div>
  </div>

  <div class="tabs">
    <div class="tab active" onclick="switchTab('realtime')">实时监控</div>
    <div class="tab" onclick="switchTab('daily')">今日统计</div>
    <div class="tab" onclick="switchTab('cumul')">累计统计</div>
    <div class="tab" onclick="switchTab('exposure')">曝光补发</div>
  </div>

  <!-- 实时监控 -->
  <div id="tab-realtime" class="tab-content active">
    <div class="section">
      <div class="section-title">RTA 竞价</div>
      <div class="cards" id="rtaCards"></div>
    </div>
    <div class="section">
      <div class="section-title">点击追踪 & 转化回调</div>
      <div class="cards" id="clickCards"></div>
    </div>
    <div class="section">
      <div class="section-title">单路由点击 & 转化明细</div>
      <table>
        <thead><tr><th>路由</th><th>点击数</th><th>微博成功</th><th>转化回调</th><th>回调成功</th><th>补发PV</th><th>CTR</th><th>转化类型</th></tr></thead>
        <tbody id="routeClickStats"></tbody>
      </table>
    </div>
    <div class="section">
      <div class="section-title">单路由统计</div>
      <table>
        <thead><tr><th>路由</th><th>总请求</th><th>竞价成功</th><th>竞价失败</th><th>错误</th><th>超时</th><th>QPS</th><th>竞价率</th><th>延迟(avg/min/max)</th></tr></thead>
        <tbody id="routeStats"></tbody>
      </table>
    </div>
    <div class="section">
      <div class="section-title">路由配置</div>
      <table>
        <thead><tr><th>路由</th><th>路径</th><th>超时</th><th>QPS上限</th><th>状态</th><th>Debug</th><th>模式</th></tr></thead>
        <tbody id="routes"></tbody>
      </table>
    </div>
  </div>

  <!-- 今日统计 -->
  <div id="tab-daily" class="tab-content">
    <div class="section">
      <div class="section-title" id="dailyTitle">今日统计</div>
      <div class="cards" id="dailyCards"></div>
    </div>
  </div>

  <!-- 累计统计 -->
  <div id="tab-cumul" class="tab-content">
    <div class="section">
      <div class="section-title">累计统计（跨重启）</div>
      <div class="cards" id="cumulCards"></div>
    </div>
  </div>

  <!-- 曝光补发 -->
  <div id="tab-exposure" class="tab-content">
    <div class="section">
      <div class="section-title">曝光补发数据</div>
      <div class="cards" id="exposureCards"></div>
    </div>
    <div class="section">
      <div class="section-title">曝光配置</div>
      <table>
        <tbody id="exposureConfig">
          <tr><td style="width:200px">功能开关</td><td><button class="btn btn-sm" id="expEnabled" onclick="toggleExposure()">加载中</button></td></tr>
          <tr><td>目标点击率(%)</td><td><input type="number" id="expTargetCtr" step="0.1" min="1" max="100" style="width:80px;background:var(--card2);border:1px solid var(--border2);color:var(--text);border-radius:4px;padding:4px 8px">%</td></tr>
          <tr><td>每次点击最多补发</td><td><input type="number" id="expMaxSupp" step="1" min="1" max="100" style="width:80px;background:var(--card2);border:1px solid var(--border2);color:var(--text);border-radius:4px;padding:4px 8px"> 个PV</td></tr>
          <tr><td>冷启动点击数</td><td><input type="number" id="expMinClicks" step="1" min="0" max="10000" style="width:80px;background:var(--card2);border:1px solid var(--border2);color:var(--text);border-radius:4px;padding:4px 8px"> 次</td></tr>
          <tr><td></td><td><button class="btn btn-on" onclick="saveExposureConfig()">保存配置</button></td></tr>
        </tbody>
      </table>
    </div>
  </div>
</div>

<script>
let routesCache=[];

function fmt(n){return (n||0).toLocaleString()}
function pct(n){return (n||0).toFixed(1)+'%'}
function barColor(pct){return pct>=80?'var(--green)':pct>=50?'var(--yellow)':'var(--red)'}
function uptimeStr(sec){
  if(!sec)return '';
  let d=Math.floor(sec/86400),h=Math.floor(sec%86400/3600),m=Math.floor(sec%3600/60);
  return d>0?d+'天'+h+'小时':h>0?h+'小时'+m+'分':m+'分钟'
}

function switchTab(t){
  document.querySelectorAll('.tab-content').forEach(e=>e.classList.remove('active'));
  document.querySelectorAll('.tab').forEach(e=>e.classList.remove('active'));
  document.getElementById('tab-'+t).classList.add('active');
  event.target.classList.add('active');
  if(t==='daily')loadDaily();
  if(t==='cumul')loadCumul();
  if(t==='exposure')loadExposure();
}

function buildCard(label,value,unit,sub,cls,barPct){
  let bar=barPct!==undefined?'<div class="bar" style="width:'+Math.min(barPct,100)+'%"></div>':'';
  return '<div class="card '+cls+'"><div class="label">'+label+'</div><div class="value '+cls+'">'+value+'<span class="unit">'+(unit||'')+'</span></div>'+(sub?'<div class="sub">'+sub+'</div>':'')+bar+'</div>'
}

async function load(){
  try{
    let s=await fetch('/api/stats').then(r=>r.json());

    // RTA cards
    let bidRate=s.bid_rate||0;
    document.getElementById('rtaCards').innerHTML=
      buildCard('总请求',fmt(s.total),'','QPS '+fmt(s.qps),'','')+
      buildCard('竞价成功',fmt(s.bid_yes),'','',barPct=undefined,'green')+
      buildCard('竞价失败',fmt(s.bid_no),'','','yellow')+
      buildCard('竞价率',pct(bidRate),'','有效请求基准','green',bidRate)+
      buildCard('平均延迟',(s.avg_ms||0),'ms','max '+(s.max_ms||0)+'ms','')+
      buildCard('错误',fmt(s.errors),'','超时 '+fmt(s.timeouts||0),s.errors>0?'red':'green');

    // Click & Callback cards
    let clickRate=s.click_total>0?(s.click_weibo_ok/s.click_total*100):0;
    let cbRate=s.callback_total>0?(s.callback_qtt_ok/s.callback_total*100):0;
    document.getElementById('clickCards').innerHTML=
      buildCard('点击总数',fmt(s.click_total),'','微博OK '+fmt(s.click_weibo_ok),'card-click',undefined)+
      buildCard('点击微博成功',fmt(s.click_weibo_ok),'','失败 '+fmt(s.click_weibo_err),'card-click blue')+
      buildCard('点击成功率',pct(clickRate),'','','card-click')+
      buildCard('转化回调',fmt(s.callback_total),'','趣头条OK '+fmt(s.callback_qtt_ok),'card-cb',undefined)+
      buildCard('回调趣头条成功',fmt(s.callback_qtt_ok),'','失败 '+fmt(s.callback_qtt_err),'card-cb purple')+
      buildCard('回调成功率',pct(cbRate),'','','card-cb');

    // Uptime
    document.getElementById('uptime').textContent='运行 '+uptimeStr(s.uptime_sec);
    document.getElementById('time').textContent=new Date().toLocaleTimeString();

    // Route stats
    if(s.routes){
      document.getElementById('routeStats').innerHTML=s.routes.map(x=>
        '<tr><td>'+x.name+'</td><td>'+fmt(x.total)+'</td>'+
        '<td class="green">'+fmt(x.bid_yes)+'</td>'+
        '<td class="yellow">'+fmt(x.bid_no)+'</td>'+
        '<td class="'+(x.errors>0?'red':'')+'">'+fmt(x.errors)+'</td>'+
        '<td class="'+(x.timeouts>0?'red':'text2')+'">'+fmt(x.timeouts)+'</td>'+
        '<td>'+fmt(x.qps)+'</td>'+
        '<td><span class="'+(x.bid_rate>=80?'green':x.bid_rate>=50?'yellow':'red')+'">'+pct(x.bid_rate)+'</span></td>'+
        '<td class="text2">'+(x.avg_ms||0)+' / '+(x.min_ms||0)+' / '+(x.max_ms||0)+' ms</td></tr>'
      ).join('');
    }

    // Route click stats (from route_click_stats in ClickStats)
    if(s.route_click_stats){
      document.getElementById('routeClickStats').innerHTML=s.route_click_stats.map(x=>{
        let types='';
        if(x.callback_types){
          let m={'1':'激活','2':'下单','3':'注册','4':'付费','7':'次留','9':'三留','10':'七留','21':'表单'};
          types=Object.keys(x.callback_types).map(k=>(m[k]||k)+':'+x.callback_types[k]).join(' ');
        }
        return '<tr><td>'+x.route+'</td><td>'+fmt(x.click_total)+'</td>'+
        '<td class="green">'+fmt(x.click_weibo_ok)+'</td>'+
        '<td class="purple">'+fmt(x.callback_total)+'</td>'+
        '<td class="green">'+fmt(x.callback_qtt_ok)+'</td>'+
        '<td class="blue">'+fmt(x.supplement_pv)+'</td>'+
        '<td><span class="'+(x.ctr<=25?'green':x.ctr<=50?'yellow':'red')+'">'+pct(x.ctr)+'</span></td>'+
        '<td class="text2">'+(types||'-')+'</td></tr>';
      }).join('');
    }
    let r=await fetch('/api/routes').then(r=>r.json());
    routesCache=r;
    document.getElementById('routes').innerHTML=r.map((x,i)=>
      '<tr><td>'+x.name+'</td><td class="text2">'+x.path+'</td><td>'+x.timeout_ms+'ms</td>'+
      '<td>'+(x.max_qps>0?x.max_qps:'不限')+'</td>'+
      '<td><button class="btn btn-sm '+(x.enabled?'btn-on':'btn-off')+'" onclick="toggleEnable('+i+')">'+(x.enabled?'启用':'已停')+'</button></td>'+
      '<td><button class="btn btn-sm '+(x.debug?'btn-on':'btn-off')+'" onclick="toggleDebug('+i+')">'+(x.debug?'开':'关')+'</button></td>'+
      '<td><span class="tag '+(x.test_mode?'tag-test':'tag-prod')+'">'+(x.test_mode?'测试':'正式')+'</span></td></tr>'
    ).join('');
  }catch(e){console.error(e)}
  setTimeout(load,2000);
}

async function loadDaily(){
  try{
    let d=await fetch('/api/daily-stats').then(r=>r.json());
    document.getElementById('dailyTitle').textContent='今日统计 · '+d.date;
    let br=d.bid_rate||0;
    document.getElementById('dailyCards').innerHTML=
      buildCard('总请求',fmt(d.total),'','','')+
      buildCard('竞价成功',fmt(d.bid_yes),'','','green')+
      buildCard('竞价失败',fmt(d.bid_no),'','','yellow')+
      buildCard('竞价率',pct(br),'','','green',br)+
      buildCard('错误',fmt(d.errors),'','超时 '+fmt(d.timeouts),d.errors>0?'red':'green')+
      buildCard('超时率',pct(d.timeout_rate),'','','');
  }catch(e){console.error(e)}
}

async function loadCumul(){
  try{
    let c=await fetch('/api/cumul-stats').then(r=>r.json());
    let br=c.bid_rate||0;
    document.getElementById('cumulCards').innerHTML=
      buildCard('总请求',fmt(c.total),'','','')+
      buildCard('竞价成功',fmt(c.bid_yes),'','','green')+
      buildCard('竞价失败',fmt(c.bid_no),'','','yellow')+
      buildCard('竞价率',pct(br),'','','green',br)+
      buildCard('错误',fmt(c.errors),'','超时 '+fmt(c.timeouts),c.errors>0?'red':'green')+
      buildCard('超时率',pct(c.timeout_rate),'','','');
  }catch(e){console.error(e)}
}

async function toggleDebug(i){
  let x=routesCache[i];if(!x)return;
  await fetch('/api/debug',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({name:x.name,debug:!x.debug})});
  load();
}

async function toggleEnable(i){
  let x=routesCache[i];if(!x)return;
  await fetch('/api/enable',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({name:x.name,enabled:!x.enabled})});
  load();
}

async function resetStats(){
  if(!confirm('确定重置所有实时统计？每日和累计统计不受影响。'))return;
  await fetch('/api/reset',{method:'POST'});
  load();
}

let exposureEnabled=false;
async function loadExposure(){
  try{
    let d=await fetch('/api/exposure').then(r=>r.json());
    exposureEnabled=d.enabled;
    let ctr=d.current_ctr||0;
    let targetCtr=d.target_ctr||20;
    let ctrColor=ctr<=targetCtr*1.1?'var(--green)':ctr<=targetCtr*2?'var(--yellow)':'var(--red)';
    document.getElementById('exposureCards').innerHTML=
      buildCard('当前CTR',pct(ctr),'','目标 '+pct(targetCtr),'','')+
      buildCard('点击数',fmt(d.clicks),'','','card-click')+
      buildCard('补发PV',fmt(d.supplement_pv),'','微博收到曝光','card-cb')+
      buildCard('总曝光',fmt(d.total_impressions),'','点击+补发','','')+
      buildCard('功能状态',d.enabled?'开启':'关闭','','','','')+
      buildCard('还需补发',d.clicks>0?fmt(Math.max(0,Math.ceil(d.clicks/(targetCtr/100)-d.clicks)-d.supplement_pv)):'0','','达到目标CTR还需','card-click');
    document.getElementById('expEnabled').textContent=d.enabled?'开启':'关闭';
    document.getElementById('expEnabled').className='btn btn-sm '+(d.enabled?'btn-on':'btn-off');
    document.getElementById('expTargetCtr').value=d.target_ctr;
    document.getElementById('expMaxSupp').value=d.max_supplement_per_req;
    document.getElementById('expMinClicks').value=d.min_clicks_before_start;
  }catch(e){console.error(e)}
  setTimeout(loadExposure,3000);
}

async function toggleExposure(){
  exposureEnabled=!exposureEnabled;
  await fetch('/api/exposure',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({enabled:exposureEnabled})});
  loadExposure();
}

async function saveExposureConfig(){
  let cfg={
    enabled:exposureEnabled,
    target_ctr:parseFloat(document.getElementById('expTargetCtr').value),
    max_supplement_per_req:parseInt(document.getElementById('expMaxSupp').value),
    min_clicks_before_start:parseInt(document.getElementById('expMinClicks').value)
  };
  await fetch('/api/exposure',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(cfg)});
  alert('配置已保存');
  loadExposure();
}

load();
</script>
</body>
</html>`
