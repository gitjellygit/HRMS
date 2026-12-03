"use client";
import {useCallback,useEffect,useRef,useState} from "react";
import {ChevronDown,ChevronRight,RefreshCw} from "lucide-react";

type Day={date:string;count:number};
type Shot={id:number;captured_at:string;href:string};
const PAGE_SIZE=12;
const localDay=(date:Date)=>{
 const year=date.getFullYear();
 const month=String(date.getMonth()+1).padStart(2,"0");
 const day=String(date.getDate()).padStart(2,"0");
 return year+"-"+month+"-"+day;
};
const dayLabel=(day:string)=>{
 const parts=day.split("-").map(Number);
 return new Date(parts[0],parts[1]-1,parts[2]).toLocaleDateString(undefined,
  {weekday:"short",day:"numeric",month:"short",year:"numeric"});
};
const dateBounds=(day:string)=>{
 const [year,month,date]=day.split("-").map(Number);
 return {start:new Date(year,month-1,date).toISOString(),
         end:new Date(year,month-1,date+1).toISOString()};
};

export default function ScreenshotDayGallery({api,deviceId}:{api:string;deviceId:number}){
 const [days,setDays]=useState<Day[]>([]);
 const [expanded,setExpanded]=useState<string|null>(null);
 const [shots,setShots]=useState<Shot[]>([]);
 const [daysLoading,setDaysLoading]=useState(false);
 const [loading,setLoading]=useState(false);
 const [error,setError]=useState("");
 const [hasMore,setHasMore]=useState(false);
 const urls=useRef<string[]>([]);
 const pageController=useRef<AbortController|null>(null);
 const clearShots=useCallback(()=>{
  pageController.current?.abort();
  urls.current.forEach(URL.revokeObjectURL);
  urls.current=[];
  setShots([]);
  setHasMore(false);
 },[]);
 const loadDays=useCallback(async(signal?:AbortSignal)=>{
  setDaysLoading(true);setError("");
  try{
   const params=new URLSearchParams({device_id:String(deviceId),
     tz_offset_minutes:String(-new Date().getTimezoneOffset())});
   const response=await fetch(api+"/activity-agent/screenshots/days?"+params,
    {credentials:"include",cache:"no-store",signal});
   if(!response.ok)throw new Error("Could not load screenshot dates. Verify HR access.");
   const rows:Day[]=await response.json();
   if(signal?.aborted)return;
   setDays(rows);
   setExpanded(previous=>{
    if(previous!==null && rows.some(row=>row.date===previous))return previous;
    // Only today's images open automatically. Past dates always start collapsed.
    const today=localDay(new Date());
    return rows.some(row=>row.date===today)?today:null;
   });
  }catch(e){
   if(!signal?.aborted)setError((e as Error).message);
  }finally{
   if(!signal?.aborted)setDaysLoading(false);
  }
 },[api,deviceId]);
 useEffect(()=>{
  const controller=new AbortController();
  void loadDays(controller.signal);
  return()=>{controller.abort();pageController.current?.abort();
    urls.current.forEach(URL.revokeObjectURL);urls.current=[];};
 },[loadDays]);
 const loadPage=useCallback(async(day:string,offset:number)=>{
  pageController.current?.abort();
  const controller=new AbortController();
  pageController.current=controller;
  setLoading(true);setError("");
  const {start,end}=dateBounds(day);
  const params=new URLSearchParams({device_id:String(deviceId),
   limit:String(PAGE_SIZE),offset:String(offset),start_at:start,end_at:end});
  const created:string[]=[];
  try{
   const response=await fetch(api+"/activity-agent/screenshots?"+params,
    {credentials:"include",cache:"no-store",signal:controller.signal});
   if(!response.ok)throw new Error("Could not load screenshots for this date.");
   const metadata:{id:number;captured_at:string}[]=await response.json();
   const images:Shot[]=await Promise.all(metadata.map(async item=>{
    const image=await fetch(api+"/activity-agent/screenshots/"+item.id+"/image",
      {credentials:"include",cache:"no-store",signal:controller.signal});
    if(!image.ok)throw new Error("A screenshot could not be loaded.");
    const href=URL.createObjectURL(await image.blob());created.push(href);
    return {...item,href};
   }));
   if(controller.signal.aborted){created.forEach(URL.revokeObjectURL);return;}
   urls.current.push(...created);
   setShots(previous=>offset===0?images:[...previous,...images]);
   setHasMore(metadata.length===PAGE_SIZE);
  }catch(e){
   created.forEach(URL.revokeObjectURL);
   if(!controller.signal.aborted)setError((e as Error).message);
  }finally{
   if(!controller.signal.aborted)setLoading(false);
  }
 },[api,deviceId]);
 useEffect(()=>{
  clearShots();setError("");
  if(expanded!==null)void loadPage(expanded,0);
  return()=>{pageController.current?.abort();};
 },[expanded,loadPage,clearShots]);
 return <div className="jg-monitoring-screenshot-gallery">
  <div className="jg-monitoring-detail-head">
   <div><h4>Screenshots by date</h4>
    <p>Today opens first. Older dates stay collapsed; choose a date to view images.</p></div>
   <button type="button" className="employee-cancel" disabled={daysLoading}
    onClick={()=>void loadDays()}><RefreshCw size={14}/> Refresh dates</button>
  </div>
  {daysLoading&&<p>Loading screenshot dates…</p>}
  {error&&<p className="time-form-error" role="alert">{error}</p>}
  {!daysLoading&&!error&&days.length===0&&<p>No screenshots available for this device.</p>}
  {days.map(day=><section key={day.date} className="jg-monitoring-screenshot-day">
   <button type="button" className="employee-cancel"
    aria-expanded={expanded===day.date}
    onClick={()=>setExpanded(value=>value===day.date?null:day.date)}>
    {expanded===day.date?<ChevronDown size={16}/>:<ChevronRight size={16}/>}
    {dayLabel(day.date)} — {day.count} screenshot{day.count===1?"":"s"}
   </button>
   {expanded===day.date&&<div>
    {loading&&<p>Loading protected screenshots…</p>}
    <div className="jg-monitoring-screenshot-grid">
     {shots.map(item=><figure key={item.id}>
      <img src={item.href} loading="lazy" alt={"Work-device screenshot "+new Date(item.captured_at).toLocaleString()}/>
      <figcaption>{new Date(item.captured_at).toLocaleTimeString()}</figcaption>
     </figure>)}
    </div>
    {!loading&&hasMore&&<button type="button" className="employee-cancel"
      onClick={()=>void loadPage(day.date,shots.length)}>Load 12 more</button>}
   </div>}
  </section>)}
 </div>;
}
