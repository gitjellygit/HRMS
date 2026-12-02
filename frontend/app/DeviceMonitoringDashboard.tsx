"use client";
import {useCallback,useEffect,useMemo,useState} from "react";
import {Activity,RefreshCw,Monitor,Clock3,Search,ShieldCheck} from "lucide-react";

type Device={
 id:number;employee_id:number|null;employee_name:string;device_label:string;
 status:string;last_seen:string|null;active_seconds:number;idle_seconds:number;
 apps:Record<string,number>;exit_reason:string;revoked:boolean;
 screenshots_enabled:boolean;screenshots_acknowledged:boolean;screenshots_available:boolean
};
const minutes=(value:number)=>Math.round((Number(value)||0)/60);
const elapsed=(value:string|null)=>value?new Date(value).toLocaleString():"Never";
export default function DeviceMonitoringDashboard({api}:{api:string}){
 const [devices,setDevices]=useState<Device[]>([]);
 const [search,setSearch]=useState("");
 const [selected,setSelected]=useState<number|null>(null);
 const [updated,setUpdated]=useState<Date|null>(null);
 const [loading,setLoading]=useState(false);
 const [error,setError]=useState("");
 const [shots,setShots]=useState<{id:number;captured_at:string;href:string}[]>([]);
 const [shotsLoading,setShotsLoading]=useState(false);
 const [policySaving,setPolicySaving]=useState(false);
 const [shotError,setShotError]=useState("");
 const refresh=useCallback(async (signal?:AbortSignal)=>{
  if(document.visibilityState==="hidden")return;
  setLoading(true);
  try{
   const response=await fetch(api+"/activity-agent/devices",{credentials:"include",cache:"no-store",signal});
   if(!response.ok)throw Error("Couldn't refresh monitoring. Check HR/Admin access and try again.");
   const data:Device[]=await response.json();
   if(signal?.aborted)return;
   setDevices(data);setUpdated(new Date());setError("");
  }catch(e){if(!signal?.aborted)setError((e as Error).message)}
  finally{if(!signal?.aborted)setLoading(false)}
 },[api]);
 useEffect(()=>{
  const controller=new AbortController();
  void refresh(controller.signal);
  const id=window.setInterval(()=>{if(document.visibilityState==="visible")void refresh(controller.signal)},15000);
  const onVisible=()=>{if(document.visibilityState==="visible")void refresh(controller.signal)};
  document.addEventListener("visibilitychange",onVisible);
  return()=>{controller.abort();window.clearInterval(id);document.removeEventListener("visibilitychange",onVisible)};
 },[refresh]);
 useEffect(()=>{
  if(selected===null){setShots([]);setShotError("");return}
  const controller=new AbortController();
  const urls:string[]=[];
  (async()=>{
   setShotsLoading(true);setShotError("");setShots([]);
   try{
    const response=await fetch(api+"/activity-agent/screenshots?device_id="+selected+"&limit=12",
      {credentials:"include",cache:"no-store",signal:controller.signal});
    if(!response.ok)throw new Error("Could not load screenshots. Verify HR permissions.");
    const items:{id:number;captured_at:string}[]=await response.json();
    const images=await Promise.all(items.map(async item=>{
      const r=await fetch(api+"/activity-agent/screenshots/"+item.id+"/image",
        {credentials:"include",cache:"no-store",signal:controller.signal});
      if(!r.ok)throw new Error("Some screenshots could not be loaded.");
      const href=URL.createObjectURL(await r.blob());urls.push(href);
      return {...item,href};
    }));
    if(!controller.signal.aborted)setShots(images);
   }catch(e){if(!controller.signal.aborted)setShotError((e as Error).message)}
   finally{if(!controller.signal.aborted)setShotsLoading(false)}
  })();
  return ()=>{controller.abort();urls.forEach(url=>URL.revokeObjectURL(url))};
 },[api,selected]);
 const toggleScreenshots=async (device:Device)=>{
  setPolicySaving(true);setShotError("");
  try{
   const response=await fetch(api+"/activity-agent/devices/"+device.id+"/screenshot-policy",{
     method:"PUT",credentials:"include",headers:{"Content-Type":"application/json"},
     body:JSON.stringify({enabled:!device.screenshots_enabled})});
   if(!response.ok){const body=await response.json().catch(()=>({detail:"Could not update device screenshot policy."}));throw new Error(body.detail||"Could not update device screenshot policy.");}
   await refresh();
  }catch(e){setShotError((e as Error).message)}
  finally{setPolicySaving(false)}
 };
 const assigned=useMemo(()=>devices.filter(d=>d.employee_id!==null&&!d.revoked),[devices]);
 const filtered=useMemo(()=>assigned.filter(d=>(d.employee_name+" "+d.device_label).toLowerCase().includes(search.toLowerCase())),[assigned,search]);
 const detail=assigned.find(d=>d.id===selected);
 const online=assigned.filter(d=>d.status==="monitoring").length;
 return <section className="employee-surface jg-monitoring" aria-label="Employee activity monitoring">
  <div className="jg-monitoring-heading">
   <div><h2><Activity size={20}/> Live device monitoring</h2><p>Activity summaries from authorized company laptops. Refreshes every 15 seconds; a device is offline if HRMS has not accepted a heartbeat for over 100 seconds. Internet access alone does not imply active monitoring. Not a live screen view.</p></div>
   <button type="button" className="employee-cancel" onClick={()=>void refresh()} disabled={loading}><RefreshCw size={15} aria-hidden="true"/> {loading?"Refreshing…":"Refresh"}</button>
  </div>
  <div className="jg-monitoring-summary">
   <div><span>Assigned devices</span><strong>{assigned.length}</strong></div>
   <div><span>Reporting now</span><strong>{online}</strong></div>
   <div><span>No recent heartbeat</span><strong>{assigned.length-online}</strong></div>
   <div><span>Last refreshed</span><strong className="jg-monitoring-timestamp">{updated?updated.toLocaleTimeString():"Not yet"}</strong></div>
  </div>
  {error&&<p className="time-form-error" role="alert">{error}</p>}
  <div className="jg-monitoring-tools">
   <label><Search size={16}/><input type="search" placeholder="Find employee or laptop" value={search} onChange={e=>setSearch(e.target.value)} aria-label="Find employee or laptop"/></label>
   <span>{filtered.length} shown · select a card for details</span>
  </div>
  <div className="jg-monitoring-grid">
   {filtered.map(d=><button type="button" key={d.id} onClick={()=>setSelected(d.id===selected?null:d.id)} aria-pressed={selected===d.id} className={"jg-monitoring-card "+(selected===d.id?"is-selected":"")}>
    <div className="jg-monitoring-card-heading"><div className="jg-monitoring-avatar"><Monitor size={18}/></div><span className={"jg-monitoring-state "+(d.status==="monitoring"?"online":"offline")}>{d.status==="monitoring"?"Reporting":d.status==="stopped"?"Stopped":"No heartbeat"}</span></div>
    <strong>{d.employee_name}</strong><small>{d.device_label}</small>
    <div className="jg-monitoring-times"><div><span>Active</span><b>{minutes(d.active_seconds)}m</b></div><div><span>Idle</span><b>{minutes(d.idle_seconds)}m</b></div></div>
    <span className="jg-monitoring-seen">Top reported app: {Object.entries(d.apps||{}).sort((a,b)=>b[1]-a[1])[0]?.[0]||"Not reported"}</span>
    <span className="jg-monitoring-seen"><Clock3 size={13}/> Last update: {elapsed(d.last_seen)}</span>
   </button>)}
  </div>
  {!filtered.length&&<p className="jg-device-empty">{assigned.length?"No employees match your search.":"No assigned laptops yet. Assign a pending laptop under Analytics → Employee device monitoring."}</p>}
  {detail&&<section className="jg-monitoring-detail" aria-label={"Activity details for "+detail.employee_name}>
   <div className="jg-monitoring-detail-head"><div><h3>{detail.employee_name} · {detail.device_label}</h3><p>Most recently reported cumulative activity totals. Values may reset when the companion restarts.</p></div><button type="button" className="employee-cancel" onClick={()=>setSelected(null)}>Close details</button></div>
   <div className="jg-monitoring-apps">
    {Object.entries(detail.apps||{}).sort((a,b)=>b[1]-a[1]).slice(0,10).map(([name,seconds])=><div key={name}><span>{name}</span><strong>{minutes(seconds)} min</strong></div>)}
    {!Object.keys(detail.apps||{}).length&&<p>No application usage reported yet. Check the device is reporting and its last heartbeat is recent.</p>}
   </div>
   {detail.exit_reason&&<p>Exit reason: {detail.exit_reason}</p>}
   <div className="jg-monitoring-screenshot-controls">
    <h4>Work-device screenshots</h4>
    <p>Optional, disclosed capture of the primary work desktop every 5 minutes. Images are encrypted, HR-restricted and deleted after 7 days. Employees must acknowledge capture on their laptop before the first upload.</p>
    <button type="button" className="employee-cancel" disabled={policySaving||(!detail.screenshots_available&&!detail.screenshots_enabled)} onClick={()=>void toggleScreenshots(detail)}>
      {policySaving?"Saving…":detail.screenshots_enabled?"Disable screenshots for device":"Request screenshots from device"}
    </button>
    <span>{!detail.screenshots_available?"Screenshot storage is disabled on the server; configure the encryption key and enable the feature first.":detail.screenshots_enabled?(detail.screenshots_acknowledged?"Employee acknowledged screenshot policy":"Waiting for employee acknowledgement"):"Screenshot capture not requested"}</span>
   </div>
   <div className="jg-monitoring-screenshot-gallery">
    <h4>Recent screenshots</h4>
    {shotsLoading&&<p>Loading protected screenshots…</p>}
    {shotError&&<p className="time-form-error" role="alert">{shotError}</p>}
    {!shotsLoading&&!shotError&&!shots.length&&<p>No screenshots are available for this device.</p>}
    <div className="jg-monitoring-screenshot-grid">
     {shots.map(item=><figure key={item.id}><img src={item.href} alt={"Work-device screenshot "+new Date(item.captured_at).toLocaleString()} loading="lazy"/><figcaption>{new Date(item.captured_at).toLocaleString()}</figcaption></figure>)}
    </div>
   </div>
   <p className="jg-monitoring-disclosure"><ShieldCheck size={15}/> The agent reports aggregate application activity. Optional employee-acknowledged work screenshots are retained for up to 7 days. It does not report keystrokes, browser URLs or live screen video.</p>
  </section>}
 </section>;

}
