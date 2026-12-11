"""Keep controlled Tool processes out of original application accounting."""
import importlib.util
from pathlib import Path
import tempfile
import unittest

SPEC=importlib.util.spec_from_file_location("runtime_proof",Path(__file__).resolve().parents[1]/"RunAa10ZoneGoWorldCaptureProof.py")
proof=importlib.util.module_from_spec(SPEC);SPEC.loader.exec_module(proof)

def utc(second):return "2026-12-09T00:%02d:%02d+00:00"%(second//60,second%60)
def process(role,pid):return dict(role=role,pid=pid,identity_valid=True,stat_after=dict(starttime_ticks=pid),exe_after="/bin/"+role,cmd_sha_after="a"*64,
 PSS_bytes=100,RSS_bytes=120,private_resident_base_bytes=90,private_hugetlb_bytes=0,swap_bytes=0,swap_PSS_bytes=0,self_CPU_percent_one_core=1,self_CPU_interval_seconds_boottime=2)
def row(second,scope,processes):return dict(scope=scope,container_id=scope,snapshot=dict(clock=dict(utc=utc(second),uptime_seconds=second),
 clock_end=dict(utc=utc(second),UTC_resolution_seconds=1),processes=processes,cgroup={"memory.current":500,"memory.peak":600,"memory.swap.current":0,"cpu.stat":"usage_usec %d"%(second*1000)}))
def fixture():
 phases=["before-World.Program.Main","metrics-idle-before-Character","metrics-Character-start","metrics-idle-after-return","completed"]
 app=dict(timeline=[dict(phase=p,utc=utc(10+i*10),process_id=101) for i,p in enumerate(phases)],worker_pid=202,timeline_dropped=0)
 rows=[]
 for time in [11,13,21,23,31,33,41,43]:
  rows+=[row(time,"sdk",[process("application",101),process("go_worker",202)]),row(time,"mysql",[process("mysql",303)])]
 return app,rows

class Metrics(unittest.TestCase):
 def summarize(self,app,rows):
  summary=dict(collector_joined=True,errors=[])
  with tempfile.TemporaryDirectory() as temp:proof.summarize_runtime_metrics(Path(temp),rows,summary,app)
  return summary
 def test_later_scene_tool_is_retained_separately(self):
  app,rows=fixture();rows.append(row(60,"sdk",[process("application",404),process("go_worker",505)]))
  result=self.summarize(app,rows)
  self.assertTrue(result["measurement_accepted"])
  self.assertEqual({g["identities"][0]["pid"] for g in result["groups"] if g["role"]=="application"},{101})
  self.assertTrue(any(g["role"]=="application_outside_application_timeline" and g["phase"]=="after-original-application" for g in result["groups"]))
 def test_foreign_process_during_application_still_rejects(self):
  app,rows=fixture();rows.append(row(34,"sdk",[process("application",404)]))
  result=self.summarize(app,rows)
  self.assertFalse(result["measurement_accepted"]);self.assertTrue(result["application_identity_mismatches"])
 def test_foreign_worker_during_application_still_rejects(self):
  app,rows=fixture();rows.append(row(34,"sdk",[process("go_worker",909)]))
  result=self.summarize(app,rows)
  self.assertFalse(result["measurement_accepted"]);self.assertTrue(result["application_identity_mismatches"])
 def test_reused_numeric_pid_after_exit_is_not_original_identity(self):
  app,rows=fixture();foreign=process("application",101);foreign["stat_after"]["starttime_ticks"]=999;foreign["cmd_sha_after"]="b"*64
  rows.append(row(60,"sdk",[foreign]));result=self.summarize(app,rows)
  self.assertTrue(result["measurement_accepted"])
  identities=[i for g in result["groups"] if g["role"]=="application" for i in g["identities"]]
  self.assertEqual({i["starttime_ticks"] for i in identities},{101})
 def test_incomplete_timeline_cannot_accept_measurement(self):
  app,rows=fixture();app["timeline"].pop();result=self.summarize(app,rows)
  self.assertFalse(result["measurement_accepted"])

 def test_five_original_hold_windows_are_required_instead_of_two_roaming(self):
  phases=["before-World.Program.Main","metrics-idle-before-Character","metrics-original-population-one-idle",
   "metrics-original-population-five-idle","metrics-original-population-one-after-extra","hold-position-after-population-idle",
   "metrics-idle-after-return","completed"]
  app=dict(timeline=[dict(phase=p,utc=utc(10+i*10),process_id=101) for i,p in enumerate(phases)],worker_pid=202,timeline_dropped=0,
   canonical_character=dict(original_population=dict(schema="original-hold-multi-owner-population-v1",simultaneous_original_NPCs=5)))
  rows=[]
  for t in [11,13,21,23,31,33,41,43,51,53,61,63,71,73]:
   rows+=[row(t,"sdk",[process("application",101),process("go_worker",202)]),row(t,"mysql",[process("mysql",303)])]
  result=self.summarize(app,rows)
  self.assertTrue(result["measurement_accepted"])
  self.assertIn("metrics-original-population-five-idle",result["required_application_phases"])
  self.assertNotIn("metrics-original-population-two-idle",result["required_application_phases"])
  rows=[r for r in rows if r["snapshot"]["clock"]["utc"] not in (utc(41),utc(43))]
  result=self.summarize(app,rows)
  self.assertFalse(result["measurement_accepted"])
  self.assertTrue(any(r["phase"]=="metrics-original-population-five-idle" for r in result["missing_required_coverage"]))
 def test_six_original_hold_windows_require_the_actual_priest_population(self):
  phases=["before-World.Program.Main","metrics-idle-before-Character","metrics-original-population-one-idle",
   "metrics-original-population-six-idle","metrics-original-population-one-after-extra","hold-position-after-population-idle",
   "metrics-idle-after-return","completed"]
  app=dict(timeline=[dict(phase=p,utc=utc(10+i*10),process_id=101) for i,p in enumerate(phases)],worker_pid=202,timeline_dropped=0,
   canonical_character=dict(original_population=dict(schema="original-hold-priest-population-v1",simultaneous_original_NPCs=6)))
  rows=[]
  for t in [11,13,21,23,31,33,41,43,51,53,61,63,71,73]:
   rows+=[row(t,"sdk",[process("application",101),process("go_worker",202)]),row(t,"mysql",[process("mysql",303)])]
  result=self.summarize(app,rows)
  self.assertTrue(result["measurement_accepted"])
  self.assertIn("metrics-original-population-six-idle",result["required_application_phases"])
  self.assertNotIn("metrics-original-population-two-idle",result["required_application_phases"])
  rows=[r for r in rows if r["snapshot"]["clock"]["utc"] not in (utc(41),utc(43))]
  result=self.summarize(app,rows)
  self.assertFalse(result["measurement_accepted"])
  self.assertTrue(any(r["phase"]=="metrics-original-population-six-idle" for r in result["missing_required_coverage"]))
 def test_nine_original_hold_windows_require_the_actual_priest_population(self):
  phases=["before-World.Program.Main","metrics-idle-before-Character","metrics-original-population-one-idle",
   "metrics-original-population-nine-idle","metrics-original-population-one-after-extra","hold-position-after-population-idle",
   "metrics-idle-after-return","completed"]
  app=dict(timeline=[dict(phase=p,utc=utc(10+i*10),process_id=101) for i,p in enumerate(phases)],worker_pid=202,timeline_dropped=0,
   canonical_character=dict(original_population=dict(schema="original-hold-priest-population-v1",simultaneous_original_NPCs=9)))
  rows=[]
  for t in [11,13,21,23,31,33,41,43,51,53,61,63,71,73]:
   rows+=[row(t,"sdk",[process("application",101),process("go_worker",202)]),row(t,"mysql",[process("mysql",303)])]
  result=self.summarize(app,rows)
  self.assertTrue(result["measurement_accepted"])
  self.assertIn("metrics-original-population-nine-idle",result["required_application_phases"])
  self.assertNotIn("metrics-original-population-two-idle",result["required_application_phases"])
  rows=[r for r in rows if r["snapshot"]["clock"]["utc"] not in (utc(41),utc(43))]
  result=self.summarize(app,rows)
  self.assertFalse(result["measurement_accepted"])
  self.assertTrue(any(r["phase"]=="metrics-original-population-nine-idle" for r in result["missing_required_coverage"]))
 def test_ten_original_hold_windows_require_the_actual_priest_population(self):
  phases=["before-World.Program.Main","metrics-idle-before-Character","metrics-original-population-one-idle",
   "metrics-original-population-ten-idle","metrics-original-population-one-after-extra","hold-position-after-population-idle",
   "metrics-idle-after-return","completed"]
  app=dict(timeline=[dict(phase=p,utc=utc(10+i*10),process_id=101) for i,p in enumerate(phases)],worker_pid=202,timeline_dropped=0,
   canonical_character=dict(original_population=dict(schema="original-hold-priest-population-v1",simultaneous_original_NPCs=10)))
  rows=[]
  for t in [11,13,21,23,31,33,41,43,51,53,61,63,71,73]:
   rows+=[row(t,"sdk",[process("application",101),process("go_worker",202)]),row(t,"mysql",[process("mysql",303)])]
  result=self.summarize(app,rows)
  self.assertTrue(result["measurement_accepted"])
  self.assertIn("metrics-original-population-ten-idle",result["required_application_phases"])
  self.assertNotIn("metrics-original-population-two-idle",result["required_application_phases"])
  rows=[r for r in rows if r["snapshot"]["clock"]["utc"] not in (utc(41),utc(43))]
  result=self.summarize(app,rows)
  self.assertFalse(result["measurement_accepted"])
  self.assertTrue(any(r["phase"]=="metrics-original-population-ten-idle" for r in result["missing_required_coverage"]))
 def test_twelve_original_hold_windows_require_the_actual_priest_population(self):
  phases=["before-World.Program.Main","metrics-idle-before-Character","metrics-original-population-one-idle",
   "metrics-original-population-twelve-idle","metrics-original-population-one-after-extra","hold-position-after-population-idle",
   "metrics-idle-after-return","completed"]
  app=dict(timeline=[dict(phase=p,utc=utc(10+i*10),process_id=101) for i,p in enumerate(phases)],worker_pid=202,timeline_dropped=0,
   canonical_character=dict(original_population=dict(schema="original-hold-priest-population-v1",simultaneous_original_NPCs=12)))
  rows=[]
  for t in [11,13,21,23,31,33,41,43,51,53,61,63,71,73]:
   rows+=[row(t,"sdk",[process("application",101),process("go_worker",202)]),row(t,"mysql",[process("mysql",303)])]
  result=self.summarize(app,rows)
  self.assertTrue(result["measurement_accepted"])
  self.assertIn("metrics-original-population-twelve-idle",result["required_application_phases"])
  self.assertNotIn("metrics-original-population-two-idle",result["required_application_phases"])
  rows=[r for r in rows if r["snapshot"]["clock"]["utc"] not in (utc(41),utc(43))]
  result=self.summarize(app,rows)
  self.assertFalse(result["measurement_accepted"])
  self.assertTrue(any(r["phase"]=="metrics-original-population-twelve-idle" for r in result["missing_required_coverage"]))

if __name__=="__main__":unittest.main()
