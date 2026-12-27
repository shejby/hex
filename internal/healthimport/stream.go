package healthimport

import (
 "encoding/json"
 "fmt"
 "io"
 "strings"
 "time"
)
type StreamCallbacks struct { Workout func(Workout)error; Sleep func(SleepSummary)error; Metric func(HealthMetric)error }
func Stream(r io.Reader,onWorkout func(Workout)error)(Document,int,error){return StreamWithCallbacks(r,StreamCallbacks{Workout:onWorkout})}
func StreamWithCallbacks(r io.Reader,cb StreamCallbacks)(Document,int,error){
 d:=json.NewDecoder(r);doc:=Document{};count:=0;metricsSeen:=false;syncType:=""
 token,err:=d.Token();if err!=nil{return Document{},0,fmt.Errorf("%w: %v",ErrInvalidJSON,err)};if token!=json.Delim('{'){return Document{},0,ErrUnsupportedFormat}
 for d.More(){
  kt,e:=d.Token();if e!=nil{return Document{},0,fmt.Errorf("%w: %v",ErrInvalidJSON,e)};key,ok:=kt.(string);if !ok{return Document{},0,ErrInvalidJSON}
  switch key{
  case "export_date":if e=d.Decode(&doc.ExportDate);e!=nil{return Document{},0,fmt.Errorf("%w: export_date",ErrInvalidJSON)}
  case "date_range":if e=d.Decode(&doc.DateRange);e!=nil{return Document{},0,fmt.Errorf("%w: date_range",ErrInvalidJSON)}
  case "sync_type":if e=d.Decode(&syncType);e!=nil{return Document{},0,fmt.Errorf("%w: sync_type",ErrInvalidJSON)}
  case "metrics":
   t,e:=d.Token();if e!=nil||t!=json.Delim('['){return Document{},0,ErrUnsupportedFormat};metricsSeen=true
   for d.More(){
    var m struct{DisplayName string `json:"display_name"`;Unit string `json:"unit"`;DataPoints []struct{Timestamp string `json:"timestamp"`;StartDate string `json:"start_date"`;Value float64 `json:"value"`;Unit string `json:"unit"`} `json:"data_points"`}
    if e=d.Decode(&m);e!=nil{return Document{},0,fmt.Errorf("%w: metrics",ErrInvalidJSON)}
    name:=strings.ToLower(strings.TrimSpace(m.DisplayName));if name!="heart rate variability"&&name!="resting heart rate"{continue}
    for _,p:=range m.DataPoints{ts:=p.Timestamp;if ts==""{ts=p.StartDate};if _,e=time.Parse(time.RFC3339Nano,ts);e!=nil{continue};unit:=p.Unit;if unit==""{unit=m.Unit};v:=HealthMetric{Name:m.DisplayName,Timestamp:ts,Value:p.Value,Unit:unit};doc.HealthMetrics=append(doc.HealthMetrics,v);if cb.Metric!=nil{if e=cb.Metric(v);e!=nil{return Document{},0,fmt.Errorf("store health metric: %w",e)}}}
   }
   if _,e=d.Token();e!=nil{return Document{},0,fmt.Errorf("%w: metrics",ErrInvalidJSON)}
  case "sleep_summaries":
   t,e:=d.Token();if e!=nil{return Document{},0,fmt.Errorf("%w: sleep_summaries",ErrInvalidJSON)};if t==nil{break};if t!=json.Delim('['){return Document{},0,ErrUnsupportedFormat}
   for d.More(){var v SleepSummary;if e=d.Decode(&v);e!=nil{return Document{},0,fmt.Errorf("%w: sleep_summaries",ErrInvalidJSON)};if _,e=time.Parse(time.RFC3339Nano,v.SessionStart);e!=nil{continue};if _,e=time.Parse(time.RFC3339Nano,v.SessionEnd);e!=nil{continue};doc.SleepSummaries=append(doc.SleepSummaries,v);if cb.Sleep!=nil{if e=cb.Sleep(v);e!=nil{return Document{},0,fmt.Errorf("store sleep summary: %w",e)}}}
   if _,e=d.Token();e!=nil{return Document{},0,fmt.Errorf("%w: end of sleep_summaries",ErrInvalidJSON)}
  case "workouts":
   t,e:=d.Token();if e!=nil{return Document{},0,fmt.Errorf("%w: workouts",ErrInvalidJSON)};if t==nil{break};if t!=json.Delim('['){return Document{},0,ErrUnsupportedFormat}
   for d.More(){var w Workout;if e=d.Decode(&w);e!=nil{return Document{},0,fmt.Errorf("%w: workouts[%d]",ErrInvalidJSON,count)};if e=validateWorkout(count,w);e!=nil{return Document{},0,e};if cb.Workout!=nil{if e=cb.Workout(w);e!=nil{return Document{},0,fmt.Errorf("store workout %d: %w",count,e)}};count++}
   if _,e=d.Token();e!=nil{return Document{},0,fmt.Errorf("%w: end of workouts",ErrInvalidJSON)}
  default:if e=skipValue(d);e!=nil{return Document{},0,fmt.Errorf("%w: field %q",ErrInvalidJSON,key)}
  }
 }
 if _,err=d.Token();err!=nil{return Document{},0,fmt.Errorf("%w: end of document",ErrInvalidJSON)}
 if tok,e:=d.Token();e!=io.EOF{if e!=nil{return Document{},0,fmt.Errorf("%w: %v",ErrInvalidJSON,e)};return Document{},0,fmt.Errorf("%w: unexpected trailing token %v",ErrInvalidJSON,tok)}
 if syncType!=""||!metricsSeen{return Document{},0,ErrUnsupportedFormat};if err=validateDocument(doc);err!=nil{return Document{},0,err};return doc,count,nil
}
func validateWorkout(i int,w Workout)error{
 if w.ID==""||w.Type==""{return fmt.Errorf("%w: workouts[%d] requires id and type",ErrInvalidDocument,i)}
 start,err:=parseTimestamp(fmt.Sprintf("workouts[%d].start_date",i),w.StartDate);if err!=nil{return fmt.Errorf("%w: %v",ErrInvalidDocument,err)}
 end,err:=parseTimestamp(fmt.Sprintf("workouts[%d].end_date",i),w.EndDate);if err!=nil{return fmt.Errorf("%w: %v",ErrInvalidDocument,err)}
 if end.Before(start){return fmt.Errorf("%w: workouts[%d].end_date must not be before start_date",ErrInvalidDocument,i)};return nil
}
func skipValue(d *json.Decoder)error{
 tok,err:=d.Token();if err!=nil{return err};delim,ok:=tok.(json.Delim);if !ok{return nil}
 switch delim{case '{':for d.More(){if _,err=d.Token();err!=nil{return err};if err=skipValue(d);err!=nil{return err}};_,err=d.Token();return err
 case '[':for d.More(){if err=skipValue(d);err!=nil{return err}};_,err=d.Token();return err
 default:return fmt.Errorf("unexpected delimiter %q",delim)}
}
