// Package readiness provides a transparent, baseline-relative training readiness model.
package readiness

import (
 "fmt"
 "math"
 "strings"
)

type Input struct {
 SleepHours float64
 BaselineSleepHours float64
 HRV float64
 BaselineHRV float64
 RestingHR float64
 BaselineRestingHR float64
 LoadRatio float64
}

type Result struct {
 SleepScore *int `json:"sleep_score,omitempty"`
 Readiness *int `json:"readiness_score,omitempty"`
 Recommendation string `json:"recommendation"`
 Confidence int `json:"confidence"`
 Reasons []string `json:"reasons"`
 Available []string `json:"available_signals"`
 Missing []string `json:"missing_signals"`
}

// Calculate scores only signals with valid current values and personal baselines.
// Recommendations above EASY require all four inputs to avoid false confidence.
func Calculate(in Input) Result {
 var sleep, hrv, rhr, load *float64
 var available, missing []string
 if validPair(in.SleepHours,in.BaselineSleepHours) {
  v:=clamp(100*in.SleepHours/in.BaselineSleepHours,0,100); sleep=&v; available=append(available,"sleep")
 } else { missing=append(missing,"sleep") }
 if validPair(in.HRV,in.BaselineHRV) {
  v:=clamp(70+30*(in.HRV/in.BaselineHRV-1)/.25,0,100); hrv=&v; available=append(available,"hrv")
 } else { missing=append(missing,"hrv") }
 if in.RestingHR>0 && in.BaselineRestingHR>0 {
  v:=clamp(100-10*(in.RestingHR-in.BaselineRestingHR),0,100); rhr=&v; available=append(available,"resting_heart_rate")
 } else { missing=append(missing,"resting_heart_rate") }
 if in.LoadRatio>0 {
  v:=clamp(100-100*math.Max(0,in.LoadRatio-1)/.75,0,100); load=&v; available=append(available,"training_load")
 } else { missing=append(missing,"training_load") }

 result:=Result{Confidence:len(available)*25,Available:available,Missing:missing}
 if sleep!=nil {
  v:=int(math.Round(*sleep)); result.SleepScore=&v
  if in.SleepHours<in.BaselineSleepHours*.85 { result.Reasons=append(result.Reasons,fmt.Sprintf("Sleep was short: %.1f h versus your %.1f h baseline.",in.SleepHours,in.BaselineSleepHours)) }
 }
 if len(available)==0 {
  result.Recommendation="EASY"
  result.Reasons=append(result.Reasons,"Not enough recovery data yet; use an easy effort until a personal baseline is established.")
  return result
 }
 sum,weight:=0.0,0.0
 for _,part:=range []struct{value *float64; weight float64}{{sleep,.35},{hrv,.30},{rhr,.25},{load,.10}} {
  if part.value!=nil {sum+=*part.value*part.weight;weight+=part.weight}
 }
 score:=int(math.Round(sum/weight)); result.Readiness=&score
 if hrv!=nil && *hrv<60 {result.Reasons=append(result.Reasons,"HRV is below your personal baseline.")}
 if rhr!=nil && *rhr<60 {result.Reasons=append(result.Reasons,"Resting heart rate is elevated versus your baseline.")}
 if load!=nil && *load<60 {result.Reasons=append(result.Reasons,"Recent training load is high relative to your usual load.")}
 if len(result.Reasons)==0 {result.Reasons=append(result.Reasons,"Recovery signals are close to your personal baselines.")}
 complete:=len(missing)==0
 switch {
 case score<35 && len(available)>=2: result.Recommendation="SKIP"
 case complete && score>=78 && in.LoadRatio<=1.15 && in.SleepHours>=in.BaselineSleepHours*.9: result.Recommendation="LONG"
 case complete && score>=65 && in.LoadRatio<=1.3: result.Recommendation="HARD"
 default:
  result.Recommendation="EASY"
  if !complete {result.Reasons=append(result.Reasons,"Some signals are missing; HEX will not recommend a hard or long session without complete data.")}
 }
 return result
}
func validPair(v,b float64)bool{return v>0&&b>0&&!math.IsNaN(v)&&!math.IsNaN(b)&&!math.IsInf(v,0)&&!math.IsInf(b,0)}
func clamp(v,lo,hi float64)float64{return math.Max(lo,math.Min(hi,v))}
func NormalizeSignalName(v string)string{return strings.ToLower(strings.TrimSpace(v))}
