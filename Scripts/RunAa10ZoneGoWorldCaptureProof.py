"""Reproducible host orchestration: an explicit published base+owned overlays, one RAM SDK build.

The Tool uses current real Commons/Game/World producers and the production Go
runtime CLI supplied by Root. No alternate Go CLI, services or checkout copy.
"""
import argparse
import datetime as dt
import hashlib
import gzip
import io
import json
import re
from pathlib import Path
import subprocess
import struct
import sys
import tarfile
import time
import threading
from RunAa10ZoneGoAutonomyProof import load_hold_defined_fist3_inputs, hold_defined_fist_descriptors

def same_spawn_descriptor(actual, expected):
    # These descriptor fields are float32 on both producer and wire. Compare
    # their exact bits rather than Python double renderings of the same value.
    if actual.keys() != expected.keys():
        return False
    floats = {"x", "y", "z", "heading", "scale"}
    return all(struct.pack("<f", actual[key]) == struct.pack("<f", expected[key])
               if key in floats else actual[key] == expected[key] for key in actual)


def validate_solo_self_area_source(inputs):
    area = inputs.get('original_self_area_birth', False)
    assert type(area) is bool
    ground = (inputs['owner_zone_id'], inputs['spawn']['template_id']) == (179, 7648)
    assert not area or ground, 'self area is qualified only for the original4905 representative'
    if ground:
        spawn = inputs['spawn']
        assert (spawn['spawner_id'], spawn['spawner_type']) == ((4905, 3712) if area else (26613, 8503))
        assert inputs['files']['definition']['sha256'] == 'eb1cb02b7365ca008536241e657a1e6bae42bb1dd67556bb1dae2bea34cd4904'
        if area:
            assert inputs['files']['placements']['sha256'] == 'e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf'
            assert inputs['zone_origin'] == [14336, 13312] and inputs['path_block'] == [59, 58] and inputs['terrain_cell'] == [14, 14]
    return area


def validate_solo_self_area_witness(inputs, witness):
    if not validate_solo_self_area_source(inputs):
        assert 'SelfArea' not in witness
        return
    area = witness['SelfArea']
    assert area['Name'] == '4905' and area['BorrowedOriginalVertices'] is True and area['NativeRegistrationAccepted'] is False
    reports = witness['Reports']
    positives = [r for r in reports if r.get('BidirectionalStaticSeparation') is True]
    assert len(positives) == area['PositiveRoutes'] and len(positives) > 0
    assert all(r.get('NoRoute') is True and not r.get('Points') for r in reports if r not in positives)
    negative = area['OutsideNegative']
    assert negative['Decision'] == 1 and negative['NoRoute'] is True and negative['NativeRegistrationAccepted'] is False
    if inputs.get('source_cohort'):
        assert witness['SourceCohortPrepared'] is True and witness['SourceCohortSharedAreaBindings'] == 1 and witness['SourceCohortActualActors'] == 0
        assert len(witness['SourceCohort']) == len(inputs['source_cohort'])
        assert all(same_spawn_descriptor(a,b) for a,b in zip(witness['SourceCohort'],inputs['source_cohort']))


sys.dont_write_bytecode = True
REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
OUT = ROOT / 'artifacts/zonego/world-capture-schedule-probe'
DEFAULT_BASE = 'bbcca4ab119443f2e0f71bdac72376a694a750b0'
SDK = 'mcr.microsoft.com/dotnet/sdk@sha256:cc02b814237a76c4735fb6eeee87181597b5e56f2ce458a435e527674d91f4d7'
CATALOG_SHA = '62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485'
FOREIGN_HANDLER = 'AAEmu.WorldServer/AAEmu.World/Core/Network/ZoneProtocolHandler.cs'
LINK = 'Tools/AA10GoWorldDirectMirrorProbe/OriginalGameFixtures.cs'
LINKS = [LINK, 'Tools/AA10GoZoneRuntimeProbe/RuntimeGameFixtures.cs',
         'Tools/AA10GoZoneRuntimeProbe/FixtureWorldDispatcher.cs',
         'Tools/AA10GoZoneRuntimeProbe/RuntimeWorkerProcess.cs',
         'Tools/AA10GoZoneActionsProbe/ActionsTcpProxy.cs']
SCENE_LINK_OVERLAYS = frozenset({
    'Tools/AA10GoZoneActionsProbe/ActionsTcpProxy.cs',
    'Tools/AA10GoZoneRuntimeProbe/RuntimeWorkerProcess.cs',
})
WORLD_GATE_LINK = 'Tools/AA10GoZoneRuntimeProbe/FixtureWorldDispatcher.cs'
H = lambda b: hashlib.sha256(b).hexdigest()

# Read-only Linux accounting from the same two owned containers. No environment
# variables, arbitrary process arguments or unrelated host processes are saved.
PROC_METRICS_SH = r'''set -u
metric_scope=$1
metric_owner=$2
metric_cgroup_mode=$3
printf 'clock\t%s\t%s\t%s\t%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$(cut -d' ' -f1 /proc/uptime)" "$(getconf CLK_TCK)" "$(getconf PAGESIZE)"
printf 'namespace\t%s\t%s\n' "$(readlink /proc/self/ns/pid)" "$(readlink /proc/self/ns/cgroup)"
printf 'platform\t%s\t%s\n' "$(uname -srvm)" "$(grep -m1 'model name' /proc/cpuinfo | cut -d: -f2-)"
if [ -r /sys/fs/cgroup/cgroup.controllers ]; then
  metric_cgroup_version=2
  metric_self=$(awk -F: '$1 == "0" {print $3}' /proc/self/cgroup)
  metric_mount_root=$(awk '$5 == "/sys/fs/cgroup" {print $4}' /proc/self/mountinfo)
  if [ "$metric_self" = / ] && [ "$metric_mount_root" = / ] && [ "$metric_cgroup_mode" = private ]; then
    metric_cgroup_base=/sys/fs/cgroup
  elif [ "$metric_self" = "/docker/$metric_owner" ] && [ "$metric_mount_root" = "$metric_self" ]; then
    metric_cgroup_base=/sys/fs/cgroup
  elif [ "$metric_self" = "/docker/$metric_owner" ] && [ "$metric_mount_root" = / ]; then
    metric_cgroup_base="/sys/fs/cgroup$metric_self"
  else
    printf 'cgroup_identity_error\tunsupported unified mount/membership\n'; exit 2
  fi
  printf 'cgroup_identity\tunified\t%s\t%s\t%s\n' "$metric_self" "$metric_mount_root" "$metric_cgroup_base"
else
  metric_cgroup_version=1
  for metric_controller in memory cpu cpuacct pids; do
    metric_self=$(awk -F: -v controller="$metric_controller" '$2 == controller {print $3}' /proc/self/cgroup)
    metric_mount_root=$(awk -v mount="/sys/fs/cgroup/$metric_controller" '$5 == mount {print $4}' /proc/self/mountinfo)
    if [ "$metric_self" != "/docker/$metric_owner" ] || [ "$metric_mount_root" != "$metric_self" ]; then
      printf 'cgroup_identity_error\t%s mount not bound to expected container\n' "$metric_controller"; exit 2
    fi
    printf 'cgroup_identity\t%s\t%s\t%s\t%s\n' "$metric_controller" "$metric_self" "$metric_mount_root" "/sys/fs/cgroup/$metric_controller"
  done
fi
printf 'cgroup_version\t%s\n' "$metric_cgroup_version"
for metric_key in memory.current memory.peak memory.max memory.swap.current memory.swap.max memory.stat memory.events cpu.stat cpu.max pids.current pids.max; do
  printf 'cgroup_begin\t%s\n' "$metric_key"
  if [ "$metric_cgroup_version" = 2 ]; then
    if [ -r "$metric_cgroup_base/$metric_key" ]; then cat "$metric_cgroup_base/$metric_key"; else printf 'UNAVAILABLE\n'; fi
  else
    metric_path=
    case "$metric_key" in
      memory.current) metric_path=/sys/fs/cgroup/memory/memory.usage_in_bytes ;;
      memory.peak) metric_path=/sys/fs/cgroup/memory/memory.max_usage_in_bytes ;;
      memory.max) metric_path=/sys/fs/cgroup/memory/memory.limit_in_bytes ;;
      memory.stat) metric_path=/sys/fs/cgroup/memory/memory.stat ;;
      memory.swap.current) awk '$1 == "total_swap" {print $2; found=1} END {if (!found) print "UNAVAILABLE"}' /sys/fs/cgroup/memory/memory.stat ;;
      memory.swap.max) printf 'UNAVAILABLE\n' ;;
      memory.events) cat /sys/fs/cgroup/memory/memory.oom_control; printf 'failcnt '; cat /sys/fs/cgroup/memory/memory.failcnt ;;
      cpu.stat) cat /sys/fs/cgroup/cpu/cpu.stat; printf 'usage_usec '; awk '{printf "%.0f\n", $1/1000}' /sys/fs/cgroup/cpuacct/cpuacct.usage ;;
      cpu.max) printf '%s %s\n' "$(cat /sys/fs/cgroup/cpu/cpu.cfs_quota_us)" "$(cat /sys/fs/cgroup/cpu/cpu.cfs_period_us)" ;;
      pids.current) metric_path=/sys/fs/cgroup/pids/pids.current ;;
      pids.max) metric_path=/sys/fs/cgroup/pids/pids.max ;;
    esac
    if [ -n "$metric_path" ]; then cat "$metric_path" 2>/dev/null || printf 'UNAVAILABLE\n'; fi
  fi
  printf '\ncgroup_end\n'
done
for metric_status in /proc/[0-9]*/status; do
  metric_pid=${metric_status#/proc/}; metric_pid=${metric_pid%/status}
  metric_exe=$(readlink "/proc/$metric_pid/exe" 2>/dev/null) || continue
  metric_cmd=$(tr '\000' ' ' < "/proc/$metric_pid/cmdline" 2>/dev/null) || continue
  metric_role=
  if [ "$metric_scope" = sdk ]; then
    case "$metric_exe:$metric_cmd" in
      */dotnet:dotnet\ /tmp/probe/AA10GoWorldCaptureScheduleProbe.dll\ *) metric_role=application ;;
      /zoneworker:/zoneworker\ --lab-runtime-config\ /out/application-inputs/runtime.json\ --run-seconds\ 0*) metric_role=go_worker ;;
      */dotnet:*) metric_role=dotnet_build_or_sdk ;;
    esac
  else
    case "$metric_exe" in */mysqld) metric_role=mysql ;; esac
  fi
  [ -n "$metric_role" ] || continue
  printf 'proc_begin\t%s\t%s\n' "$metric_pid" "$metric_role"
  printf 'exe_before\t%s\n' "$metric_exe"
  printf 'cmd_sha_before\t%s\n' "$(sha256sum "/proc/$metric_pid/cmdline" 2>/dev/null | cut -d' ' -f1)"
  printf 'stat_before\t'; cat "/proc/$metric_pid/stat" 2>/dev/null || printf 'UNAVAILABLE'
  printf '\nstatus_begin\n'; cat "/proc/$metric_pid/status" 2>/dev/null || printf 'UNAVAILABLE\n'
  printf 'status_end\nsmaps_begin\n'; cat "/proc/$metric_pid/smaps_rollup" 2>/dev/null || printf 'UNAVAILABLE\n'
  printf 'smaps_end\nstat_after\t'; cat "/proc/$metric_pid/stat" 2>/dev/null || printf 'UNAVAILABLE'
  printf '\nexe_after\t%s\n' "$(readlink "/proc/$metric_pid/exe" 2>/dev/null)"
  printf 'cmd_sha_after\t%s\n' "$(sha256sum "/proc/$metric_pid/cmdline" 2>/dev/null | cut -d' ' -f1)"
  metric_cmd_after=$(tr '\000' ' ' < "/proc/$metric_pid/cmdline" 2>/dev/null) || metric_cmd_after=
  if [ "$metric_cmd_after" = "$metric_cmd" ]; then printf 'same_cmdline\ttrue\n'; else printf 'same_cmdline\tfalse\n'; fi
  printf 'proc_end\n'
done
printf 'clock_end\t%s\t%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$(cut -d' ' -f1 /proc/uptime)"
'''


def parse_proc_metrics(raw):
    result = dict(processes=[], cgroup={}, clock=None)
    process = None
    block = None
    values = []

    def parse_stat(value):
        # comm can contain spaces and parentheses; fields after its LAST ') '.
        _, tail = value.rsplit(') ', 1)
        fields = tail.split()
        return dict(state=fields[0], ppid=int(fields[1]), utime_ticks=int(fields[11]),
            stime_ticks=int(fields[12]), starttime_ticks=int(fields[19]),
            virtual_bytes=int(fields[20]), resident_pages=int(fields[21]))

    def parse_kib(lines):
        parsed = {}
        for line in lines:
            match = re.fullmatch(r'([^:]+):\s+(\d+)\s+kB', line)
            if match:
                parsed[match[1]] = int(match[2]) * 1024
        return parsed

    for line in raw.splitlines():
        parts = line.split('\t')
        tag = parts[0]
        if block is not None:
            if tag != block[0] + '_end':
                values.append(line)
                continue
            text_value = '\n'.join(values).strip()
            if block[0] == 'cgroup':
                if text_value == 'UNAVAILABLE':
                    result['cgroup'][block[1]] = None
                elif re.fullmatch(r'\d+', text_value):
                    result['cgroup'][block[1]] = int(text_value)
                else:
                    result['cgroup'][block[1]] = text_value
            else:
                process[block[0] + '_bytes'] = parse_kib(values)
                process[block[0] + '_available'] = 'UNAVAILABLE' not in values
            block, values = None, []
            continue
        if tag == 'clock':
            result['clock'] = dict(utc=parts[1], uptime_seconds=float(parts[2]),
                clock_ticks_per_second=int(parts[3]), page_size=int(parts[4]))
        elif tag == 'clock_end':
            result['clock_end'] = dict(utc=parts[1], uptime_seconds=float(parts[2]))
        elif tag == 'namespace':
            result['namespaces'] = dict(pid=parts[1], cgroup=parts[2])
        elif tag == 'platform':
            result['platform'] = dict(kernel_architecture='\t'.join(parts[1:2]), cpu_model='\t'.join(parts[2:]).strip())
        elif tag == 'cgroup_version':
            result['cgroup_version'] = int(parts[1])
        elif tag == 'cgroup_identity':
            result.setdefault('cgroup_identity', []).append(dict(controller=parts[1],
                membership=parts[2], mount_root=parts[3], directory=parts[4]))
        elif tag == 'cgroup_begin':
            block = ('cgroup', parts[1])
        elif tag == 'proc_begin':
            process = dict(pid=int(parts[1]), role=parts[2])
        elif tag in ('status_begin', 'smaps_begin'):
            block = (tag.removesuffix('_begin'), None)
        elif tag in ('stat_before', 'stat_after'):
            try:
                process[tag] = parse_stat('\t'.join(parts[1:]))
            except (ValueError, IndexError):
                process[tag] = None
        elif tag in ('exe_before', 'exe_after', 'same_cmdline', 'cmd_sha_before', 'cmd_sha_after'):
            process[tag] = '\t'.join(parts[1:])
        elif tag == 'proc_end':
            before, after = process.get('stat_before'), process.get('stat_after')
            process['identity_valid'] = bool(before and after and
                before['starttime_ticks'] == after['starttime_ticks'] and
                process.get('exe_before') == process.get('exe_after') and process.get('same_cmdline') == 'true' and
                re.fullmatch('[0-9a-f]{64}', process.get('cmd_sha_before', '')) and
                process.get('cmd_sha_before') == process.get('cmd_sha_after'))
            if process['identity_valid']:
                # Partial cat output followed by UNAVAILABLE is not an accepted
                # accounting value; retain raw fields but derive no memory.
                smaps = process.get('smaps_bytes', {}) if process.get('smaps_available') else {}
                required = ('Private_Clean', 'Private_Dirty')
                process['private_resident_base_bytes'] = sum(smaps[k] for k in required) if all(k in smaps for k in required) else None
                process['private_hugetlb_bytes'] = smaps.get('Private_Hugetlb')
                # HugeTLB is separate; AnonHugePages is already accounted above.
                process['PSS_bytes'] = smaps.get('Pss')
                process['RSS_bytes'] = smaps.get('Rss')
                process['swap_bytes'] = smaps.get('Swap')
                process['swap_PSS_bytes'] = smaps.get('SwapPss')
            result['processes'].append(process)
            process = None
    if block or process is not None or result['clock'] is None or 'clock_end' not in result:
        raise ValueError('Incomplete read-only Linux accounting snapshot')
    for clock in (result['clock'], result['clock_end']):
        parsed = dt.datetime.fromisoformat(clock['utc'].replace('Z', '+00:00'))
        if parsed.tzinfo is None:
            raise ValueError('Linux clock must identify UTC explicitly')
        clock['UTC_resolution_seconds'] = 1
    if result.get('cgroup_version') not in (1, 2) or not result.get('cgroup_identity'):
        raise ValueError('Container cgroup identity was not verified')
    return result


class OwnedRuntimeMetrics:
    """Bounded observer of the existing run, not another application harness."""
    def __init__(self, run, sdk_name, db_name):
        self.run, self.names = run, {'sdk': sdk_name, 'mysql': db_name}
        self.stop = threading.Event()
        self.identities = {}
        self.cgroup_modes = {}
        self.rows = []
        self.errors = []
        self.previous = {}
        self.thread = threading.Thread(target=self.observe, name='zonego-owned-runtime-metrics', daemon=True)
        (run / 'proc-metrics-method.sh').write_text(PROC_METRICS_SH, encoding='utf-8', newline='\n')

    def start(self):
        self.thread.start()

    def observe(self):
        try:
            with (self.run / 'runtime-metrics.jsonl').open('w', encoding='utf-8', newline='\n') as output:
                for sequence in range(600):
                    if self.stop.is_set():
                        break
                    for scope, name in self.names.items():
                        before = time.monotonic()
                        row = dict(sequence=sequence, scope=scope, name=name,
                            host_utc=dt.datetime.now(dt.timezone.utc).isoformat(), host_monotonic_seconds=before)
                        try:
                            if scope not in self.identities:
                                check = subprocess.run(['docker', 'inspect', '--format',
                                    '{{.Id}}|{{ index .Config.Labels "aaemu.zonego.factory-run" }}|{{.State.Running}}|{{.HostConfig.CgroupnsMode}}', name],
                                    capture_output=True, timeout=3)
                                if check.returncode != 0:
                                    row['state'] = 'not_present_yet_or_inspect_unavailable'
                                    row['inspect_stderr'] = check.stderr.decode('utf-8', errors='replace')[:1024]
                                else:
                                    identity, label, running, cgroup_mode = check.stdout.decode().strip().split('|')
                                    if label != self.run.name or not re.fullmatch('[0-9a-f]{64}', identity):
                                        raise RuntimeError('Runtime metric container ownership mismatch')
                                    if running == 'true':
                                        self.identities[scope] = identity
                                        self.cgroup_modes[scope] = cgroup_mode
                            if scope in self.identities:
                                row['container_id'] = self.identities[scope]
                                snapshot = subprocess.run(['docker', 'exec', '-i', self.identities[scope], 'sh', '-s', '--', scope,
                                    self.identities[scope], self.cgroup_modes[scope]],
                                    input=PROC_METRICS_SH.encode(), capture_output=True, timeout=4)
                                row['exec_returncode'] = snapshot.returncode
                                if snapshot.returncode == 0:
                                    row['snapshot'] = parse_proc_metrics(snapshot.stdout.decode('utf-8', errors='strict'))
                                    row['state'] = 'sampled'
                                    for process in row['snapshot']['processes']:
                                        if not process['identity_valid']:
                                            continue
                                        stat = process['stat_after']
                                        key = (row['container_id'], process['pid'], stat['starttime_ticks'], process['exe_after'], process['cmd_sha_after'], process['role'])
                                        now = row['snapshot']['clock']['uptime_seconds']
                                        end = row['snapshot']['clock_end']['uptime_seconds']
                                        ticks = stat['utime_ticks'] + stat['stime_ticks']
                                        previous = self.previous.get(key)
                                        if previous and now > previous[0] and ticks >= previous[1]:
                                            process['self_CPU_percent_one_core'] = 100 * (ticks - previous[1]) / row['snapshot']['clock']['clock_ticks_per_second'] / (now - previous[0])
                                            process['self_CPU_interval_seconds_boottime'] = now - previous[0]
                                            elapsed_min = now - previous[2]
                                            elapsed_max = end - previous[0]
                                            if elapsed_min > 0 and elapsed_max > 0:
                                                elapsed_CPU = (ticks - previous[1]) / row['snapshot']['clock']['clock_ticks_per_second']
                                                process['self_CPU_percent_one_core_lower_bound_read_window'] = 100 * elapsed_CPU / elapsed_max
                                                process['self_CPU_percent_one_core_upper_bound_read_window'] = 100 * elapsed_CPU / elapsed_min
                                        self.previous[key] = now, ticks, end
                                else:
                                    row['state'] = 'container_ended_or_exec_failed'
                                    row['error'] = snapshot.stderr.decode('utf-8', errors='replace')[:1024]
                        except Exception as error:
                            row['state'], row['error'] = 'sampling_error', repr(error)
                            self.errors.append(row)
                        row['observer_roundtrip_seconds'] = time.monotonic() - before
                        self.rows.append(row)
                        output.write(json.dumps(row, ensure_ascii=True) + '\n')
                        output.flush()
                    if self.stop.wait(1):
                        break
        except Exception as error:
            self.errors.append(dict(state='sampler_failure', error=repr(error)))

    def close(self):
        self.stop.set()
        self.thread.join(timeout=12)
        if self.thread.is_alive():
            self.errors.append(dict(state='sampler_join_timeout'))
            # Every CLI call is bounded and stop is already requested. Retain
            # the missed deadline and join the actual collector before cleanup.
            self.thread.join()
        summary = dict(schema='owned-runtime-linux-metrics.v1', snapshots=len(self.rows),
            sample_loop_sleep_seconds=1, max_iterations=600, collector_joined=not self.thread.is_alive(),
            observed_container_ids=self.identities, errors=self.errors,
            method_SHA256=H(PROC_METRICS_SH.encode()),
            limitations=['One-Hz-plus-exec-cadence observed peaks, not continuous application peak',
                'cgroup memory.peak includes SDK compilation and tmpfs; file includes shmem',
                'RSS/PSS/private resident are Linux accounting, not Windows private commit',
                'No subtraction of probe overhead; cgroup CPU includes docker-exec observer',
                'Existing Game capture and bounded worker event recording remain enabled',
                'No Native functional equivalence, RAM savings, multi-zone or scale extrapolation'])
        save(self.run / 'runtime-metrics-summary.json', summary)
        return summary


def summarize_runtime_metrics(run, rows, summary, app, artifact_prefix="runtime-metrics", write_phases=True):
    """Absolute measured costs only. A functional Native baseline is absent."""
    def stamp(value):
        return dt.datetime.fromisoformat(value.replace('Z', '+00:00')).timestamp()

    timeline = sorted((app or {}).get('timeline', []), key=lambda item: stamp(item['utc']))
    journey = (app or {}).get('canonical_character', {}).get('combat_journey', {})
    world = sorted(journey.get('World_samples', []), key=lambda item: stamp(item['utc']))
    expected_pids = {item['process_id'] for item in timeline}
    terminal = bool(timeline) and timeline[-1]['phase'] in ('completed', 'failed')
    first_utc = stamp(timeline[0]['utc']) if timeline else float('inf')
    final_utc = stamp(timeline[-1]['utc']) if terminal else float('inf')
    identity_mismatches = []
    groups = {}
    cgroup_groups = {}
    prior_cgroup = {}
    prior_process_phase = {}
    for row in rows:
        snapshot = row.get('snapshot')
        if not snapshot:
            continue
        now = stamp(snapshot['clock']['utc'])
        # Portable BusyBox/GNU UTC uses seconds. Classify the WHOLE uncertainty
        # window conservatively; never pretend printed zero fractions are ns.
        end = stamp(snapshot['clock_end']['utc']) + snapshot['clock_end']['UTC_resolution_seconds']
        within_application = bool(timeline) and now >= first_utc and end <= final_utc
        outside_application = end < first_utc or now >= final_utc
        def phase_at(instant):
            if terminal and instant >= final_utc:
                return 'after-original-application'
            phases = [item for item in timeline if stamp(item['utc']) <= instant]
            return phases[-1]['phase'] if phases else 'SDK-build-before-application'
        begin_phase, end_phase = phase_at(now), phase_at(end)
        single_phase = begin_phase == end_phase
        phase = begin_phase if single_phase else 'transition:' + begin_phase + '->' + end_phase
        state = phase
        if phase == 'metrics-Character-start':
            states = [item for item in world if stamp(item['utc']) <= now]
            if states:
                state = states[-1]['label']
        row['application_phase'] = phase
        row['sample_window_single_application_phase'] = single_phase
        row['sample_window_begin_phase'] = begin_phase
        row['sample_window_end_phase'] = end_phase
        row['World_state_label'] = state
        cg = snapshot['cgroup']
        cg_group = cgroup_groups.setdefault((row['scope'], phase), dict(scope=row['scope'], phase=phase,
            memory_current_bytes=[], lifetime_memory_peak_including_build_bytes=[], swap_current_bytes=[],
            SDK_application_and_worker_PSS_sum_bytes=[], CPU_percent_one_core=[], cpu_max=cg.get('cpu.max'),
            memory_max=cg.get('memory.max'), swap_max=cg.get('memory.swap.max'),
            memory_stat_last=cg.get('memory.stat'), memory_events_last=cg.get('memory.events')))
        for key, field in [('memory.current', 'memory_current_bytes'), ('memory.peak', 'lifetime_memory_peak_including_build_bytes'),
                           ('memory.swap.current', 'swap_current_bytes')]:
            if isinstance(cg.get(key), int):
                cg_group[field].append(cg[key])
        cg_group['memory_stat_last'] = cg.get('memory.stat')
        cg_group['memory_events_last'] = cg.get('memory.events')
        cpu = dict(line.split() for line in (cg.get('cpu.stat') or '').splitlines())
        if 'usage_usec' in cpu:
            current = snapshot['clock']['uptime_seconds'], int(cpu['usage_usec'])
            previous = prior_cgroup.get(row['container_id'])
            if single_phase and previous and previous[2] == phase and current[0] > previous[0] and current[1] >= previous[1]:
                cg_group['CPU_percent_one_core'].append(100 * (current[1] - previous[1]) / 1_000_000 / (current[0] - previous[0]))
            prior_cgroup[row['container_id']] = (*current, phase if single_phase else None)
        # The SDK can run the controlled Scene Tool after the real Program has
        # exited. Keep those costs, but never attribute its distinct process to
        # the completed application merely because the DLL name is identical.
        def measured_role(process):
            role = process['role']
            if role not in ('application', 'go_worker'):
                return role
            if not within_application:
                return role + ('_outside_application_timeline' if outside_application else '_timeline_boundary')
            expected = expected_pids if role == 'application' else {(app or {}).get('worker_pid')}
            if process['pid'] not in expected:
                mismatch = dict(role=role, pid=process['pid'], container_id=row['container_id'],
                    starttime_ticks=process['stat_after']['starttime_ticks'], command_SHA256=process['cmd_sha_after'])
                if mismatch not in identity_mismatches:
                    identity_mismatches.append(mismatch)
            return role
        pair = [process for process in snapshot['processes'] if process['identity_valid'] and
                measured_role(process) in ('application', 'go_worker') and process.get('PSS_bytes') is not None]
        if row['scope'] == 'sdk' and sorted(process['role'] for process in pair) == ['application', 'go_worker']:
            row['SDK_application_and_worker_PSS_sum_bytes'] = sum(process['PSS_bytes'] for process in pair)
            cg_group['SDK_application_and_worker_PSS_sum_bytes'].append(row['SDK_application_and_worker_PSS_sum_bytes'])
        for process in snapshot['processes']:
            if not process['identity_valid']:
                continue
            key = (row['scope'], measured_role(process), phase)
            group = groups.setdefault(key, dict(scope=key[0], role=key[1], phase=key[2], samples=0,
                RSS_bytes=[], PSS_bytes=[], private_resident_base_bytes=[], private_hugetlb_bytes=[],
                swap_bytes=[], swap_PSS_bytes=[],
                self_CPU_percent_one_core=[], self_CPU_interval_seconds_boottime=[], identities=[]))
            group['samples'] += 1
            identity = dict(container_id=row['container_id'], pid=process['pid'],
                starttime_ticks=process['stat_after']['starttime_ticks'], exe=process['exe_after'],
                command_SHA256=process['cmd_sha_after'])
            if identity not in group['identities']:
                group['identities'].append(identity)
            process_key = (row['container_id'], process['pid'], process['stat_after']['starttime_ticks'],
                process['exe_after'], process['cmd_sha_after'])
            same_phase_CPU = single_phase and prior_process_phase.get(process_key) == phase
            process['CPU_interval_within_same_application_phase'] = same_phase_CPU
            prior_process_phase[process_key] = phase if single_phase else None
            for field in ('RSS_bytes', 'PSS_bytes', 'private_resident_base_bytes', 'private_hugetlb_bytes',
                          'swap_bytes', 'swap_PSS_bytes',
                          'self_CPU_percent_one_core', 'self_CPU_interval_seconds_boottime'):
                value = process.get(field)
                if value is not None and (not field.startswith('self_CPU') or same_phase_CPU):
                    group[field].append(value)
    def stats(values):
        values = sorted(values)
        n = len(values)
        if not n:
            return dict(samples=0, minimum=None, median=None, observed_peak=None)
        return dict(samples=n, minimum=values[0], median=(values[(n - 1) // 2] + values[n // 2]) / 2,
            observed_peak=values[-1])

    result_groups = []
    for group in groups.values():
        for field, values in list(group.items()):
            if field.endswith('_bytes') or field in ('self_CPU_percent_one_core', 'self_CPU_interval_seconds_boottime'):
                group[field] = stats(values)
        result_groups.append(group)
    required_phases = ('before-World.Program.Main', 'metrics-idle-before-Character',
        'metrics-Character-start', 'metrics-idle-after-return')
    population = (app or {}).get('canonical_character', {}).get('original_population')
    if population:
        # Character-start becomes a transition into the explicit population
        # windows. Require every real idle window AND the later canonical case.
        hold = population.get('schema') in ('original-hold-population-v1','original-hold-no-posture-population-v1','original-hold-mixed-population-v1','original-hold-multi-owner-population-v1','original-hold-priest-population-v1','original-multi-ai-population-v1')
        middle = {2:'two',3:'three',4:'four',5:'five',6:'six',9:'nine',10:'ten',12:'twelve',14:'fourteen'}.get(population['simultaneous_original_NPCs'],str(population['simultaneous_original_NPCs'])) if hold or population.get('original_self_area_cohort') else 'two'
        required_phases = ('before-World.Program.Main', 'metrics-idle-before-Character',
            'metrics-original-population-one-idle', 'metrics-original-population-'+middle+'-idle',
            'metrics-original-population-one-after-extra', 'hold-position-after-population-idle' if hold else 'other-roaming-after-population-idle',
            'metrics-idle-after-return')
        summary['measurement_scope'] = 'original one/'+middle+'/one idle activation windows, canonical case and startup/cleanup'
    summary['required_application_phases'] = required_phases
    if (app or {}).get('npc_corpse_stop'):
        # This separate lifecycle control stops the host before corpse expiry.
        # It has no post-return worker phase; retain startup/active sampling and
        # all collector/identity/error checks without claiming that idle coverage.
        required_phases = required_phases[:-1]
        summary['measurement_scope'] = 'startup and active canonical control only; no post-return idle worker coverage'

    missing = []
    for role in ('application', 'go_worker', 'mysql'):
        for phase in required_phases:
            if role == 'go_worker' and phase == 'before-World.Program.Main':
                continue
            matching = [g for g in result_groups if g['role'] == role and g['phase'] == phase]
            if not matching or not any(g['PSS_bytes']['samples'] and g['private_resident_base_bytes']['samples'] for g in matching):
                missing.append(dict(role=role, phase=phase, reason='no valid PSS/private resident sample'))
            if not matching or not any(g['self_CPU_percent_one_core']['samples'] for g in matching):
                missing.append(dict(role=role, phase=phase, reason='no valid self CPU interval within same phase and identity'))
    for scope in ('sdk', 'mysql'):
        for phase in required_phases:
            matching = cgroup_groups.get((scope, phase))
            if not matching or not matching['memory_current_bytes'] or not matching['CPU_percent_one_core']:
                missing.append(dict(scope=scope, phase=phase, reason='no cgroup memory/current CPU interval sample'))
    for group in cgroup_groups.values():
        for field in ('memory_current_bytes', 'lifetime_memory_peak_including_build_bytes', 'swap_current_bytes',
                      'SDK_application_and_worker_PSS_sum_bytes', 'CPU_percent_one_core'):
            group[field] = stats(group[field])
    valid_main_pids = {identity['pid'] for g in result_groups if g['role'] == 'application' for identity in g['identities']}
    application_pid_agrees = bool(timeline) and {item['process_id'] for item in timeline} == valid_main_pids
    summary.update(groups=result_groups, cgroup_groups=list(cgroup_groups.values()), missing_required_coverage=missing,
        application_PID_agrees_with_original_timeline=application_pid_agrees,
        application_timeline_terminal=terminal, application_identity_mismatches=identity_mismatches,
        classification_source_SHA256=H(Path(__file__).read_bytes()),
        timeline_dropped=(app or {}).get('timeline_dropped'),
        max_observer_roundtrip_seconds=max((row.get('observer_roundtrip_seconds', 0) for row in rows), default=None),
        sample_count=len(rows),
        measurement_accepted=bool(summary.get('collector_joined') and not summary.get('errors') and
            not missing and application_pid_agrees and terminal and not identity_mismatches and (app or {}).get('timeline_dropped') == 0))
    # Annotated per-sample phase data remains separate from the compact summary.
    if write_phases:
        with (run / (artifact_prefix + '-phases.jsonl')).open('w', encoding='utf-8', newline='\n') as output:
            for row in rows:
                output.write(json.dumps(row, ensure_ascii=True) + '\n')
    save(run / (artifact_prefix + '-summary.json'), summary)
    return summary


def read(path):
    return json.loads(path.read_text(encoding='utf-8-sig'))


def save(path, value):
    path.write_text(json.dumps(value, indent=2, ensure_ascii=False) + '\n', encoding='utf-8')


def repo_path(name):
    path = Path(name)
    assert not path.is_absolute() and '..' not in path.parts
    result = (REPO / path).resolve()
    assert result.is_relative_to(REPO)
    return result


def level_read_controls_accepted(application, two_zones):
    # Aggregate only the existing canonical application's own control results.
    # A read has no authority to activate another AI family.
    characters = [application.get('canonical_character') or {}]
    if two_zones:
        characters.append(application.get('secondary_zone_character') or {})
    for character in characters:
        control = (character.get('combat_journey') or {}).get('level_read_control') or {}
        if not (control.get('passed') is True and control.get('same_lives') is True and
                control.get('manual_Level_HP_or_H4_assignment') is False):
            return False
    return True


def hold_lifecycle_defeats_accepted(canonical, template_id=3484):
    """Verify only the bounded sequential Player outcomes; no gameplay authority."""
    if type(template_id) is not int or template_id not in (3484,10584,7669):
        return False
    zone, level = (179,5) if template_id == 3484 else (142,7)
    def complete_life(life, kind):
        if not isinstance(life, dict) or set(life) != {'Assignment', 'ObjId', 'Kind', 'Token', 'SnapshotSha256'}:
            return False
        assignment, digest = life['Assignment'], life['SnapshotSha256']
        return (type(life['Kind']) is int and life['Kind'] == kind and type(life['ObjId']) is int and 0 < life['ObjId'] < 1 << 24 and
                type(life['Token']) is int and life['Token'] > 0 and isinstance(assignment, dict) and
                set(assignment) == {'Directory', 'ConnectionSerial', 'Endpoint', 'Epoch', 'Profile'} and
                assignment['Endpoint'] == {'ZoneId': zone, 'InstanceId': 0} and
                all(type(assignment[k]) is int and assignment[k] > 0 for k in ('Directory', 'ConnectionSerial', 'Epoch', 'Profile')) and
                isinstance(digest, dict) and set(digest) == set('ABCD') and
                all(type(v) is int and 0 <= v < 1 << 64 for v in digest.values()) and any(digest.values()))

    if not isinstance(canonical, dict):
        return False
    control = canonical.get('entry_control') or {}
    if not isinstance(control, dict):
        return False
    if template_id in (10584,7669) and control.get('NPC_template_id') != template_id:
        return False
    birth, player = control.get('NPC_A') or {}, control.get('Player_life')
    if not isinstance(birth, dict):
        return False
    npc, ref = birth.get('Life'), birth.get('ActorRef') or {}
    if not (complete_life(npc, 1) and complete_life(player, 0) and npc['Assignment'] == player['Assignment'] and
            birth.get('ObjId') == npc['ObjId'] and
            isinstance(ref, dict) and set(ref) == {'Epoch', 'WorldToken', 'Generation', 'LocalSession', 'ZoneID', 'InstanceID', 'ID', 'Kind'} and
            ref['ID'] == npc['ObjId'] and ref['Epoch'] == npc['Assignment']['Epoch'] and ref['Kind'] == 1 and
            ref['WorldToken'] == npc['Token'] and ref['ZoneID'] == zone and ref['InstanceID'] == 0 and
            type(ref['Generation']) is int and ref['Generation'] > 0):
        return False
    defeats = canonical.get('preceding_defeated_Player_sessions')
    if not isinstance(defeats, list) or len(defeats) > 1 or canonical.get('maximum_sequential_ordinary_Players') != 2:
        return False
    for prior in defeats:
        if not isinstance(prior, dict):
            return False
        loss = prior.get('entry_control') or {}
        if not isinstance(loss, dict):
            return False
        if template_id in (10584,7669) and loss.get('NPC_template_id') != template_id:
            return False
        if not (prior.get('passed') and prior.get('original_Character_Create_requested_level') == level and loss.get('passed') and
                loss.get('Player_defeated') and loss.get('defeated_Player_HP') == 0 and loss.get('NPC_survived_Player') and
                type(loss.get('surviving_NPC_HP')) is int and loss['surviving_NPC_HP'] > 0 and loss.get('Player_EOF_joined') and
                loss.get('NPC_A') == birth and complete_life(loss.get('Player_life'), 0) and
                loss['Player_life']['Assignment'] == npc['Assignment'] and loss['Player_life'] != player and
                loss.get('GM_command_used') is False and loss.get('manual_NPC_pose_HP_target_or_DoDie') is False):
            return False
    return True


def validate_solo_population_pair(primary, extra):
    """Only original, separately qualified source pairs; no actor permission."""
    assert extra['schema'] == primary['schema'] and extra.get('population_idle_only') is True
    assert extra['zone_origin'] == primary['zone_origin']
    a=(primary['owner_zone_id'],primary['spawn']['template_id'],primary['spawn']['spawner_id'])
    b=(extra['owner_zone_id'],extra['spawn']['template_id'],extra['spawn']['spawner_id'])
    if primary.get('original_self_area_birth'):
        assert validate_solo_self_area_source(primary) and validate_solo_self_area_source(extra)
        assert a == b == (179,7648,4905) and not same_spawn_descriptor(primary['spawn'],extra['spawn'])
        assert primary['files'] == extra['files'] and primary['static_spec'] == extra['static_spec']
        assert primary['path_block'] == extra['path_block'] and primary['terrain_cell'] == extra['terrain_cell']
        for source in (primary,extra):
            cohort=source['source_cohort'];assert len(cohort) in (2,5)
            assert len(cohort)==len(primary['source_cohort'])
            assert all(same_spawn_descriptor(a,b) for a,b in zip(cohort,primary['source_cohort']))
            assert same_spawn_descriptor(cohort[0],primary['spawn']) and same_spawn_descriptor(cohort[-1],extra['spawn'])
        return True
    if a==(179,7648,26613):
        assert b==(179,3475,134225) and primary['spawn']['spawner_type']==8503 and extra['spawn']['spawner_type']==3372
        assert primary['zone_origin']==[14336,13312] and primary['path_block']==[59,58] and primary['terrain_cell']==[14,14]
        assert extra['path_block']==[61,59] and extra['terrain_cell']==[15,14]
        assert primary['files']['definition']==extra['files']['definition'] and extra['files']['definition']['sha256']=='eb1cb02b7365ca008536241e657a1e6bae42bb1dd67556bb1dae2bea34cd4904'
        assert primary['files']['placements']==extra['files']['placements']
        spec=extra['static_spec'];sha='e7b9583ae2bc384950eaf7c3c8e886bb4ec2b3bd49f7651b2b00ba26cb567435'
        assert spec['SHA256']==extra['files']['static']['sha256']==sha and spec['Records']==580 and spec['Parts']==1024
        assert spec['WorldMin']==dict(X=15360,Y=14336) and spec['WorldMax']==dict(X=16384,Y=15360)
        assert spec.get('QueryEntityMask',0)==0 and spec.get('PartSelectionProfile','')=='' # Go omits zero only for this exact pinned legacy source.
        return True
    assert a==(149,1599,36555) and b==(149,1599,36552)
    assert extra['files']==primary['files'] and extra['static_spec']==primary['static_spec']
    assert extra['path_block']==primary['path_block'] and extra['terrain_cell']==primary['terrain_cell']
    return False


def main():
    method_before = H(Path(__file__).read_bytes())
    parser = argparse.ArgumentParser()
    parser.add_argument('--go-proof', type=Path, required=True)
    parser.add_argument('--level-read-control', action='store_true', help='Existing frontend TCP regression and canonical same-life level-up read control')
    parser.add_argument('--csharp-freeze', type=Path, required=True)
    parser.add_argument('--additional-csharp-freeze', type=Path, action='append', default=[])
    parser.add_argument('--base-commit', default=DEFAULT_BASE)
    parser.add_argument('--go-published-snapshot', action='store_true')
    parser.add_argument('--go-current-frozen-source', action='store_true')
    parser.add_argument('--supplement', action='store_true')
    parser.add_argument('--mode', choices=('eligibility', 'stop-drain', 'player-scene', 'guard-setup', 'guard-scene', 'guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world'))
    parser.add_argument('--eligibility-slice', type=Path)
    parser.add_argument('--guard-db', type=Path)
    parser.add_argument('--extracted-assets', type=Path)
    parser.add_argument('--guard-catalog', type=Path)
    parser.add_argument('--movement-catalog', type=Path)
    parser.add_argument('--route-witness', type=Path)
    parser.add_argument('--multi-guard', action='store_true')
    parser.add_argument('--two-zones', action='store_true')
    parser.add_argument('--roaming3497-inputs', type=Path)
    parser.add_argument('--roaming3497-sha256')
    parser.add_argument('--solo-roaming-inputs', type=Path)
    parser.add_argument('--aggressive-roaming-neighbor', action='store_true', help='Co-simulate only original1599/36555 beside accepted1598 on their shared qualified physical cell')
    parser.add_argument('--solo-population-inputs', type=Path)
    parser.add_argument('--solo-population-sha256')
    parser.add_argument('--solo-population-proof', type=Path)
    parser.add_argument('--population-lua-seed', type=int, default=1, help='explicit original Lua RNG initialization for the population laboratory; not native process RNG replay')
    parser.add_argument('--solo-roaming-sha256')
    parser.add_argument('--hold-position-inputs', type=Path)
    parser.add_argument('--hold-position-sha256')
    parser.add_argument('--hold-no-posture-inputs', type=Path)
    parser.add_argument('--hold-no-posture-sha256')
    parser.add_argument('--hold-armed-no-posture-inputs', type=Path)
    parser.add_argument('--hold-armed-no-posture-sha256')
    parser.add_argument('--hold-crossarm-inputs',type=Path)
    parser.add_argument('--hold-crossarm-sha256')
    parser.add_argument('--hold-priest-inputs',type=Path)
    parser.add_argument('--hold-priest-sha256')
    parser.add_argument('--hold-defined-fist3-inputs', type=Path)
    parser.add_argument('--hold-defined-fist3-sha256')
    parser.add_argument('--reactive-roaming3497', action='store_true')
    parser.add_argument('--reactive-roaming3497-return-only', action='store_true', help='same canonical scene; reuse prior backoff evidence and stop Player input after NPC displacement exceeds4m')
    parser.add_argument('--roaming-death-respawn', action='store_true', help='same original3497 slot: canonical combat death, original50s respawn, fresh life and corpse cleanup')
    parser.add_argument('--focus-scenario', choices=('roaming-lifecycle', 'reactive-roaming', 'aggro-two-players', 'other-roaming', 'aggressive-roaming', 'hold-position', 'hold-lifecycle'))
    parser.add_argument('--preflight-hosted-replay',type=Path)
    parser.add_argument('--preflight-hosted-replay-sha256')
    parser.add_argument('--preflight-only', action='store_true', help='same runtime/character source validators in the existing Tool; no World/MySQL or gameplay')
    parser.add_argument('--character-level', type=int, help='explicit focused canonical Create level; preflight and actual session share the same resolver')
    parser.add_argument('--second-zone-source', type=Path)
    parser.add_argument('--second-zone-sha256')
    parser.add_argument('--second-zone-motion-manifest', type=Path)
    parser.add_argument('--second-zone-motion-sha256')
    parser.add_argument('--repeat-guard', action='store_true')
    parser.add_argument('--npc-death-respawn', action='store_true')
    parser.add_argument('--npc-corpse-stop', action='store_true')
    parser.add_argument('--npc-forced-retire-death', action='store_true')
    parser.add_argument('--npc-live-retire-auto', action='store_true')
    parser.add_argument('--continuous-combat', action='store_true')
    parser.add_argument('--skill-families', action='store_true')
    parser.add_argument('--second-route-witness', type=Path)
    parser.add_argument('--second-route-sha256')
    parser.add_argument('--second-nav-root', type=Path)
    parser.add_argument('--combat-sync', type=Path)
    parser.add_argument('--scene-static', type=Path)
    parser.add_argument('--application-bootstrap', action='store_true')
    parser.add_argument('--full-compact', type=Path)
    parser.add_argument('--client-pak', type=Path)
    parser.add_argument('--reuse-application-bootstrap-proof', type=Path)
    parser.add_argument('--application-bootstrap-only', action='store_true')
    parser.add_argument('--go-runtime-diagnostics', action='store_true', help='opt-in file-only worker heap/CPU diagnostics; profiling changes measured overhead')
    args = parser.parse_args()
    multi_ai_population = args.aggressive_roaming_neighbor and args.focus_scenario=='hold-position'
    assert bool(args.hold_defined_fist3_inputs) == bool(args.hold_defined_fist3_sha256)
    assert not args.hold_defined_fist3_inputs or multi_ai_population
    hold_population_sources = args.focus_scenario=='hold-position' or (args.focus_scenario=='hold-lifecycle' and bool(args.hold_crossarm_inputs))
    assert bool(args.roaming3497_inputs) == bool(args.roaming3497_sha256)
    assert bool(args.solo_roaming_inputs) == bool(args.solo_roaming_sha256)
    assert bool(args.hold_position_inputs) == bool(args.hold_position_sha256)
    assert not args.hold_position_inputs or (args.focus_scenario in ('hold-position', 'hold-lifecycle') and args.roaming3497_inputs and args.two_zones and args.application_bootstrap_only and (not args.solo_roaming_inputs or multi_ai_population))
    assert args.focus_scenario not in ('hold-position', 'hold-lifecycle') or args.hold_position_inputs
    assert bool(args.hold_no_posture_inputs) == bool(args.hold_no_posture_sha256)
    assert not args.hold_no_posture_inputs or (hold_population_sources and args.hold_position_inputs)
    assert bool(args.hold_armed_no_posture_inputs) == bool(args.hold_armed_no_posture_sha256)
    assert not args.hold_armed_no_posture_inputs or (args.focus_scenario in ('hold-position','hold-lifecycle') and args.hold_position_inputs and
        args.reactive_roaming3497_return_only)
    assert not args.solo_roaming_inputs or (args.roaming3497_inputs and args.two_zones and args.application_bootstrap_only)
    assert not args.reactive_roaming3497 or args.roaming3497_inputs
    assert not args.reactive_roaming3497_return_only or args.reactive_roaming3497
    assert not args.roaming_death_respawn or (args.reactive_roaming3497_return_only and args.application_bootstrap_only)
    assert not args.focus_scenario or (args.application_bootstrap_only and args.reactive_roaming3497)
    assert args.focus_scenario != 'roaming-lifecycle' or args.roaming_death_respawn
    assert args.focus_scenario != 'other-roaming' or args.solo_roaming_inputs
    assert args.focus_scenario != 'aggressive-roaming' or args.solo_roaming_inputs
    assert not args.aggressive_roaming_neighbor or args.focus_scenario in ('aggressive-roaming','hold-position')
    assert not multi_ai_population or (args.solo_roaming_inputs and args.hold_position_inputs and args.hold_no_posture_inputs and args.hold_armed_no_posture_inputs and args.hold_priest_inputs and args.hold_crossarm_inputs)
    assert not (args.focus_scenario and args.roaming_death_respawn and args.focus_scenario != 'roaming-lifecycle')
    assert not args.preflight_only or (args.application_bootstrap_only and not args.go_runtime_diagnostics and not args.level_read_control)
    assert args.character_level is None or (args.focus_scenario and 1 <= args.character_level <= 255)
    assert not args.level_read_control or (args.application_bootstrap_only and args.application_bootstrap and args.mode == 'guard-main-world' and not any((args.multi_guard, args.repeat_guard, args.continuous_combat, args.skill_families)))
    assert not args.go_runtime_diagnostics or (args.application_bootstrap_only and args.application_bootstrap and not args.reuse_application_bootstrap_proof)
    assert not args.application_bootstrap or args.mode == 'guard-main-world'
    assert not (args.multi_guard and args.repeat_guard)
    assert not args.skill_families or (args.application_bootstrap_only and args.application_bootstrap and args.mode == 'guard-main-world' and not any((args.continuous_combat, args.multi_guard, args.repeat_guard, args.npc_death_respawn)))
    assert not args.continuous_combat or (args.application_bootstrap_only and args.application_bootstrap and args.mode == 'guard-main-world' and not args.multi_guard and not args.repeat_guard and not args.npc_death_respawn)
    assert not args.npc_live_retire_auto or (args.npc_death_respawn and not args.npc_forced_retire_death and not args.npc_corpse_stop)
    assert not args.npc_forced_retire_death or (args.npc_death_respawn and not args.npc_corpse_stop)
    assert not args.npc_corpse_stop or args.npc_death_respawn
    assert not args.npc_death_respawn or args.repeat_guard
    assert not args.repeat_guard or (args.application_bootstrap_only and args.application_bootstrap and args.mode == 'guard-main-world')
    assert not args.multi_guard or (args.application_bootstrap_only and args.application_bootstrap and args.mode == 'guard-main-world')
    assert not args.go_current_frozen_source or (args.application_bootstrap_only and args.application_bootstrap and args.mode == 'guard-main-world')
    assert not (args.go_current_frozen_source and args.go_published_snapshot)
    assert not args.multi_guard or (args.second_route_witness and args.second_route_sha256 and len(args.second_route_sha256) == 64)
    assert args.multi_guard or not (args.second_route_witness or args.second_route_sha256 or args.second_nav_root)
    assert not args.reuse_application_bootstrap_proof or args.application_bootstrap
    assert not args.application_bootstrap_only or (args.application_bootstrap and not args.reuse_application_bootstrap_proof)
    assert not args.two_zones or (args.application_bootstrap_only and args.application_bootstrap and args.mode=='guard-main-world' and not any((args.multi_guard,args.repeat_guard,args.continuous_combat,args.skill_families)))
    assert args.two_zones == bool(args.second_zone_source) == bool(args.second_zone_sha256)
    assert bool(args.second_zone_motion_manifest) == bool(args.second_zone_motion_sha256)
    assert not args.second_zone_motion_manifest or args.two_zones
    BASE = args.base_commit
    assert len(BASE) == 40 and all(c in '0123456789abcdef' for c in BASE)
    assert subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=REPO).decode().strip() == BASE
    assert not args.supplement or args.mode not in ('player-scene', 'guard-setup', 'guard-scene', 'guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world')
    uses_factory_mysql = args.mode in ('guard-world-factory', 'guard-main-world') and not args.preflight_only
    private_inputs = {}
    assert not args.mode or args.supplement or args.mode in ('player-scene', 'guard-setup', 'guard-scene', 'guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world'), '--mode requires --supplement or a focused scene mode'
    if args.supplement:
        assert args.eligibility_slice
        p = args.eligibility_slice
        assert p.resolve().is_relative_to(ROOT / 'artifacts/zonego') and p.is_file() and p.stat().st_size <= 128 * 1024
        assert H(p.read_bytes()) == 'd5ddc9b7ef94b795b86c6b69af4cf3366c1d4ef259ab8c02e9603e296a287cb9'
        private_inputs = {str(p.resolve()): H(p.read_bytes())}
    source137_setup = None
    source137_setup_sha = None
    if args.mode == 'guard-main-world' and args.application_bootstrap_only and not any((args.multi_guard,args.repeat_guard,args.continuous_combat,args.skill_families)):
        setup = read(args.route_witness)
        if setup.get('schema') == 'source137-scene-corridor-v1':
            source137_setup,source137_setup_sha = setup,H(args.route_witness.read_bytes())
            assert setup['ConfiguredStaticSetSeparated'] and setup['Source137OpaquePositive'] and not setup['ObservedActorsOrWorldEncounter']
            assert setup['Input']['StaticSceneSHA']=='ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b'
            assert setup['Input']['TemplateID']==8172 and setup['Input']['ModelID']==10 and setup['Input']['SpawnerID']==100200
    assert not args.preflight_only or source137_setup is not None, 'preflight v1 requires the qualified source137 canonical cohort; other character profiles are not yet supported'
    catalog_path = REPO / 'AAEmu.ZoneGo/internal/entity/testdata/content.zgpack'
    catalog_expected = CATALOG_SHA
    guard_mounts = []
    if args.mode in ('guard-setup', 'guard-scene', 'guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world'):
        assert args.guard_db and args.extracted_assets and args.guard_catalog and args.movement_catalog and args.route_witness and args.combat_sync
        assets = args.extracted_assets.resolve()
        assert assets.is_relative_to(ROOT / 'artifacts/zonego') and assets.is_dir()
        combat_source = (ROOT / 'artifacts/battlerage-tiger-passives-20260920/combat_sync_event_list.g').resolve()
        assert args.combat_sync.resolve() == combat_source
        fixed = {
            args.guard_db.resolve(): 'c23213f4ab042b0db9938a94a3b892c0830bfbf33e874f533c78762b40a29285',
            (REPO / 'AAEmu.Game/Data/Creatures.xml'): '9face8a5cd414b851178d59ce44c5cd49225f380ad18981e037a4ff8c2c3cb99',
            assets / 'game/worlds/main_world/world.xml': '83b94752055ff1750a3af8cb49fd5c57a5ac0afca8a82c419655904e6665005b',
            assets / 'game/worlds/main_world/cells/015_014/client/terrain/heightmap.dat': 'a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5',
            args.combat_sync.resolve(): '9467bfbc2dc0d18af45fe33c891f691685238af18a506859f618bf0100a301f4',
            args.guard_catalog.resolve(): '3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7',
            args.movement_catalog.resolve(): 'ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61',
            args.route_witness.resolve(): (source137_setup_sha or ('e82f208668867db2dd5f491943f8d003b93c3c8501c884bd687848923a9c1bca' if args.mode in ('guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world') else '7264f91dcd49ae71cb9bb76170a656ff3c057c904a7950c25daf5d22c2bf0c1c')),
        }
        if args.mode in ('guard-scene', 'guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world'):
            assert args.scene_static
            static_path = (ROOT / 'artifacts/zonego/npc-autonomous-owner-frontier/cell-015014-lot2/route-static-enclosure-admission.v1.json').resolve()
            assert args.scene_static.resolve() == static_path
            fixed.update({
                static_path: 'ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b',
                assets / 'game/worlds/main_world/paths/061_058/netmission0.bai': 'a7c645b249fc4ed637923cbe2c79cc21d0026e257ef6590c301bb9e7aff44fca',
                assets / 'game/worlds/main_world/paths/061_058/vertsmission0.bai': '85fed777559c5481bfb02ac6119dfe3f4cd5f23246325d807305862a73f8e2a6',
            })
        for path, expected in fixed.items():
            assert path.is_file() and (path.is_relative_to(ROOT / 'artifacts/zonego') or path.is_relative_to(REPO) or path == combat_source)
            assert H(path.read_bytes()) == expected, str(path)
        assert args.guard_db.stat().st_size <= 16 * 1024 * 1024
        catalog_path = args.guard_catalog.resolve(); catalog_expected = fixed[catalog_path]
        private_inputs.update({str(p): h for p, h in fixed.items()})
        guard_mounts = [
            '--mount', f'type=bind,source={args.guard_db.resolve()},target=/guard-content/Data/compact.sqlite3,readonly',
            '--mount', f'type=bind,source={REPO}/AAEmu.Game/Data/Creatures.xml,target=/guard-content/Data/Creatures.xml,readonly',
            '--mount', f'type=bind,source={assets}/game/worlds,target=/guard-assets/game/worlds,readonly',
            '--mount', f'type=bind,source={args.combat_sync.resolve()},target=/guard-assets/game/combat_sync_event_list.g,readonly',
            '--mount', f'type=bind,source={args.route_witness.resolve()},target=/guard-route.json,readonly',
            '--mount', f'type=bind,source={args.movement_catalog.resolve()},target=/movement.zgpack,readonly',
        ]
    second_motion = None
    if args.two_zones:
        second_zone_path=args.second_zone_source.resolve()
        assert second_zone_path.is_relative_to(ROOT/'artifacts/zonego') and second_zone_path.is_file() and second_zone_path.stat().st_size<=128*1024
        assert len(args.second_zone_sha256)==64 and H(second_zone_path.read_bytes())==args.second_zone_sha256
        second_zone=read(second_zone_path)
        assert second_zone['schema']=='second-original-zone-source-candidate-v1' and second_zone['zone_key']==142 and second_zone['World']==0
        assert second_zone['world_XML_SHA256']=='83b94752055ff1750a3af8cb49fd5c57a5ac0afca8a82c419655904e6665005b'
        assert second_zone['zone_origin']==[12288,13312,0] and second_zone['template']==8172 and second_zone['scale']==1.05
        assert second_zone['full_cell_reference_decoder']['physical_enclosures_or_clearance_accepted'] is False
        private_inputs[str(second_zone_path)]=args.second_zone_sha256
        guard_mounts+=['--mount',f'type=bind,source={second_zone_path},target=/guard-second-zone.json,readonly']
        if args.second_zone_motion_manifest:
            motion_manifest = args.second_zone_motion_manifest.resolve()
            assert motion_manifest.is_relative_to(ROOT/'artifacts/zonego') and motion_manifest.stat().st_size <= 128*1024
            assert H(motion_manifest.read_bytes()) == args.second_zone_motion_sha256
            second_motion = read(motion_manifest)
            assert second_motion['schema'] == 'source142-motion-scene-inputs-v1'
            private_inputs[str(motion_manifest)] = args.second_zone_motion_sha256
            targets = {'static':'/guard-static142.json', 'route':'/guard-route-zone142.json',
                       'net':'/guard-net142.bai', 'vertices':'/guard-vertices142.bai', 'terrain':'/guard-height142.dat'}
            fixed142 = {'net':'2e79f6470321fec5c1ecc4a827d1802fd41b3731be8126530244376225119df8',
                        'vertices':'84a9b8c7ccb20e722ef5b47eac6f5b2c74c06b25bddb0320152907a75e4fcccd',
                        'terrain':'9f5e5041a37ae877f8d2aa59a9967eb860530f0b34307b3ec524d407bf8348e0'}
            assert set(second_motion['files']) == set(targets)
            for key, target in targets.items():
                source = Path(second_motion['files'][key]['path']).resolve()
                expected = second_motion['files'][key]['sha256']
                assert source.is_relative_to(ROOT/'artifacts/zonego') and source.is_file() and source.stat().st_size <= 2<<20
                assert H(source.read_bytes()) == expected and (key not in fixed142 or expected == fixed142[key])
                private_inputs[str(source)] = expected
                guard_mounts += ['--mount',f'type=bind,source={source},target={target},readonly']
            second_query = read(Path(second_motion['files']['route']['path']))
            assert second_query['schema']=='source142-scene-motion-corridor-v1' and second_query['ConfiguredStaticSetSeparated']
            assert not second_query['ObservedActorsOrWorldEncounter'] and second_query['QueryEntityMask']==0x10107
            assert second_query['Input']['StaticSceneSHA']==second_motion['files']['static']['sha256']
            second_static_document=read(Path(second_motion['files']['static']['path']))
            part_profile=second_motion.get('part_selection_profile','')
            assert part_profile in ('','aa10-fresh-treefir-aux1-ray2-pwi3-v1')
            assert second_static_document.get('part_selection_profile','')==part_profile
            assert second_static_document['schema']==('aa10-compiled-static-motion-enclosure-v3' if part_profile else 'aa10-compiled-static-motion-enclosure-v2')
            assert second_query['Input']['Goal'][:2]==second_zone['Player'][:2]
    roaming3497 = None
    if args.roaming3497_inputs:
        assert args.two_zones and second_motion and part_profile == 'aa10-fresh-treefir-aux1-ray2-pwi3-v1'
        assert args.application_bootstrap_only and not args.reuse_application_bootstrap_proof and not any((args.multi_guard,args.repeat_guard,args.skill_families,args.level_read_control))
        rp=args.roaming3497_inputs.resolve()
        assert rp.is_relative_to(ROOT/'artifacts/zonego') and rp.stat().st_size<=128*1024 and H(rp.read_bytes())==args.roaming3497_sha256
        private_inputs[str(rp)]=args.roaming3497_sha256
        roaming3497=read(rp)
        assert roaming3497['schema']=='source3497-roaming-application-inputs-v1'
        # The shared definition widens source qualification, not this probe's
        # accepted reactive descriptor or World combat authority.
        idle_sha = roaming3497['files']['idle']['sha256']
        assert idle_sha in ('ec96f6a9de823b866b734c980ef410f0299b2e7ad53d3ad019956ea0b0d0b581',
                            '61ba0f390122eea5e0c004aae2ccf9daaa845b7571f232619cd6e08c51ada4b4')
        expected3497={'idle':idle_sha,
                      'net':'781200b811513e302eadb0c858eea2db4ab929e42e5323a1270669d9179a90cf',
                      'vertices':'4f4589ddd1b93d95a642c27d041d8785ae719416cc98367348744204fddb6515'}
        targets3497={'idle':'/roaming-idle3497.json','net':'/roaming-net3497.bai','vertices':'/roaming-verts3497.bai','route':'/roaming-route3497.json'}
        assert set(roaming3497['files'])==set(targets3497)|{'placement'}
        for key,record in roaming3497['files'].items():
            source=Path(record['path']).resolve()
            assert source.is_relative_to(ROOT/'artifacts/zonego') and source.stat().st_size<=2<<20
            assert H(source.read_bytes())==record['sha256'] and (key not in expected3497 or record['sha256']==expected3497[key])
            private_inputs[str(source)]=record['sha256']
            if key in targets3497:guard_mounts+=['--mount',f'type=bind,source={source},target={targets3497[key]},readonly']
        original=read(Path(roaming3497['files']['placement']['path']))
        rows=[x for x in original['candidates'] if x['spawn']['spawner_id']==27103]
        assert len(rows)==1 and rows[0]['spawn']==roaming3497['spawn']
        assert roaming3497['spawn']==dict(spawner_id=27103,spawner_type=3394,member_index=0,part_index=0,table_index=0,
            template_id=3497,group_type=0,group_id=0,group_member_index=0,x=815.012,y=1550.69,z=151.477,heading=0.959931,scale=1)
        rq=read(Path(roaming3497['files']['route']['path']))
        assert rq['schema']=='source3497-original-roaming-ground-routes-v1' and rq['SpawnerID']==27103 and rq['TemplateID']==3497
        assert rq['StaticSceneSHA']==second_motion['files']['static']['sha256'] and not rq['ObservedActorsOrWorldEncounter']
    hold_inputs = None
    hold_population = None
    if args.hold_position_inputs:
        hp = args.hold_position_inputs.resolve()
        assert hp.is_relative_to(ROOT / 'artifacts/zonego') and H(hp.read_bytes()) == args.hold_position_sha256
        hold_inputs = read(hp)
        hold_population = hold_inputs.get('population')
        if hold_population:
            assert hold_population_sources
            assert set(hold_population) == {'spawns', 'files'}
            assert set(hold_population['files']) == {'static', 'route'}
            for key, record in hold_population['files'].items():
                source = Path(record['path']).resolve()
                assert source.is_relative_to(ROOT / 'artifacts/zonego') and source.stat().st_size <= 2 << 20
                assert H(source.read_bytes()) == record['sha256']
                private_inputs[str(source)] = record['sha256']
                guard_mounts += ['--mount', f'type=bind,source={source},target=/hold-population-{key}.json,readonly']
            assert hold_population['files']['static']['sha256'] == '380f8f59d27e4d1b927a1ed43b20d68f6f12798bce2b7b87bbd2a713f0b93d62'
            pq = read(Path(hold_population['files']['route']['path']))
            assert pq['schema'] == 'source-original-hold-basic4-population-v1' and pq['OriginalPlacementVerified']
            assert not pq['ObservedActorsOrWorldEncounter'] and not pq['GameplayReady']
            assert pq['DefinitionSHA'] == 'e656ff92c0f5f4b519dfdac222b2a99ddb02edbf3152721bc6378cf0065f7a07'
            assert pq['StaticSceneSHA'] == hold_population['files']['static']['sha256']
            assert [s['template_id'] for s in pq['Spawns']] == [3484,3529,7651]
            assert len(hold_population['spawns']) == 2 and all(same_spawn_descriptor(a,b) for a,b in zip(pq['Spawns'][1:],hold_population['spawns']))
        assert hold_inputs['schema'] == 'source-qualified-hold-position-scene-v1' and hold_inputs['owner_zone_id'] == 179
        assert hold_inputs['spawn'] == dict(spawner_id=4795,spawner_type=3381,member_index=0,part_index=0,table_index=0,
            template_id=3484,group_type=0,group_id=0,group_member_index=0,x=805.88,y=1544.13,z=151.743,heading=-0.2618,scale=1)
        assert set(hold_inputs['files']) == {'definition', 'placements', 'route'}
        private_inputs[str(hp)] = args.hold_position_sha256
        guard_mounts += ['--mount',f'type=bind,source={hp},target=/hold-position-inputs.json,readonly']
        for key, record in hold_inputs['files'].items():
            source = Path(record['path']).resolve()
            assert source.is_relative_to(ROOT) and source.stat().st_size <= 2 << 20 and H(source.read_bytes()) == record['sha256']
            if key == 'definition': assert record['sha256'] == ('e656ff92c0f5f4b519dfdac222b2a99ddb02edbf3152721bc6378cf0065f7a07' if hold_population else '351f9ccc1b5da5e13321f0c305b0f6f818a9c89cf31c905394b3fc83eb15dfdc')
            if key == 'placements': assert record['sha256'] == 'e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf'
            private_inputs[str(source)] = record['sha256']
            target = '/hold-position-' + ('placements.g' if key == 'placements' else key + '.json')
            guard_mounts += ['--mount',f'type=bind,source={source},target={target},readonly']
        hq = read(Path(hold_inputs['files']['route']['path']))
        assert hq['schema'] == 'source3484-original-hold-ground-routes-v1' and same_spawn_descriptor(hq['Spawn'], hold_inputs['spawn'])
        assert hq['OriginalPlacementVerified'] and not hq['ObservedActorsOrWorldEncounter'] and not hq['GameplayReady']
        assert hq['StaticSceneSHA'] == (hold_population or second_motion)['files']['static']['sha256'] and len(hq['PlayerReturnPull']['Points']) >= 2
    no_posture_inputs = None
    if args.hold_no_posture_inputs:
        p = args.hold_no_posture_inputs.resolve()
        assert p.is_relative_to(ROOT/'artifacts/zonego') and p.stat().st_size <= 32 << 10 and H(p.read_bytes()) == args.hold_no_posture_sha256
        no_posture_inputs = read(p)
        assert no_posture_inputs['schema'] == 'source-qualified-hold-no-posture-inputs-v1'
        assert set(no_posture_inputs['files']) == {'definition','net','vertices','terrain','static'}
        private_inputs[str(p)] = args.hold_no_posture_sha256
        for key, record in no_posture_inputs['files'].items():
            source = Path(record['path']).resolve()
            assert source.is_relative_to(ROOT) and source.stat().st_size <= 2 << 20 and H(source.read_bytes()) == record['sha256']
            private_inputs[str(source)] = record['sha256']
            extension = '.bai' if key in ('net','vertices') else '.dat' if key == 'terrain' else '.json'
            guard_mounts += ['--mount',f'type=bind,source={source},target=/hold-no-posture-{key}{extension},readonly']
        assert no_posture_inputs['files']['definition']['sha256'] == 'da683a439f64e6113224559d2bd9676afc4fdc1abfac7492f20c58fe1d9f6ddc'
        assert no_posture_inputs['files']['static']['sha256'] == 'ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b'
    armed_hold_inputs = None
    if args.hold_armed_no_posture_inputs:
        assert (hold_population and no_posture_inputs and hold_population_sources) or (not hold_population and not no_posture_inputs), 'combined None population requires both original179 controls; other armed cases retain their distinct current life'
        p=args.hold_armed_no_posture_inputs.resolve()
        assert p.is_relative_to(ROOT/'artifacts/zonego') and p.stat().st_size <= 32 << 10 and H(p.read_bytes())==args.hold_armed_no_posture_sha256
        armed_hold_inputs=read(p)
        assert armed_hold_inputs['schema']=='source-qualified-hold-no-posture-armed-inputs-v1'
        assert set(armed_hold_inputs['files'])==({'definition','placements','net','vertices','terrain','static'}|({'population_static','net_057052','vertices_057052'} if armed_hold_inputs.get('additional_placements') is True else set()))
        assert not armed_hold_inputs.get('additional_placements') or args.focus_scenario=='hold-position'
        private_inputs[str(p)]=args.hold_armed_no_posture_sha256
        guard_mounts += ['--mount',f'type=bind,source={p},target=/hold-armed-no-posture-inputs.json,readonly']
        for key,record in armed_hold_inputs['files'].items():
            source=Path(record['path']).resolve()
            assert source.is_relative_to(ROOT) and source.stat().st_size<=2<<20 and H(source.read_bytes())==record['sha256']
            private_inputs[str(source)]=record['sha256']
            if key in ('population_static','net_057052','vertices_057052'):continue # Bound below through identical verified crossarm assets.
            extension='.g' if key=='placements' else '.bai' if key in ('net','vertices') else '.dat' if key=='terrain' else '.json'
            guard_mounts += ['--mount',f'type=bind,source={source},target=/hold-armed-no-posture-{key}{extension},readonly']
        assert armed_hold_inputs['files']['definition']['sha256']=='563dd5466969e4ca38b4cc4b6474a4a6a636a1a7097f615bff3a0ea514cb0b01'
        assert armed_hold_inputs['files']['static']['sha256']=='dd9d394d3ea1a8aaab7d2ac7a613bb0c0bfdc7818dba531195a0f74f59a5c9e2'
    assert bool(args.preflight_hosted_replay)==bool(args.preflight_hosted_replay_sha256)
    if args.preflight_hosted_replay:
        assert args.preflight_only and args.hold_crossarm_inputs
        source=args.preflight_hosted_replay.resolve()
        assert source.is_relative_to(ROOT/'artifacts/zonego') and source.stat().st_size<=64<<20 and H(source.read_bytes())==args.preflight_hosted_replay_sha256
        private_inputs[str(source)]=args.preflight_hosted_replay_sha256
        guard_mounts+=['--mount',f'type=bind,source={source},target=/preflight-hosted-transcript.jsonl,readonly']
    crossarm_inputs=None
    assert bool(args.hold_crossarm_inputs)==bool(args.hold_crossarm_sha256)
    if args.hold_crossarm_inputs:
        assert args.focus_scenario in ('hold-position','hold-lifecycle') and hold_population and no_posture_inputs and armed_hold_inputs and args.hold_priest_inputs
        assert args.character_level is None,'joint original3484/7669 control uses each source level5/7, not a global override'
        source=args.hold_crossarm_inputs.resolve()
        assert source.is_relative_to(ROOT/'artifacts/zonego') and source.stat().st_size<=32<<10 and H(source.read_bytes())==args.hold_crossarm_sha256
        crossarm_inputs=read(source)
        assert crossarm_inputs['schema']=='source-qualified-hold-crossarm-inputs-v1' and crossarm_inputs['spawner_id']==32643
        assert args.focus_scenario!='hold-lifecycle' or not crossarm_inputs.get('additional_placements'), 'lifecycle selects original32643 only;32641 remains idle-qualified'
        assert set(crossarm_inputs['files'])==({'definition','placements','net','vertices','terrain','static'}|({'net_057052','vertices_057052'} if crossarm_inputs.get('additional_placements') is True else set()))
        assert crossarm_inputs['files']['definition']['sha256']=='eb12d1da029cac283d5b333d5d5d4e864d886d1302ebcf02df8bd9a55c858c49'
        assert crossarm_inputs['files']['static']['sha256']=='1907ebd5f1f4c2f6baf510b22dc0a871c914b2124cab5d7bbc73f4ffc3380b78'
        private_inputs[str(source)]=args.hold_crossarm_sha256
        for key,record in crossarm_inputs['files'].items():
            path=Path(record['path']).resolve();assert path.is_relative_to(ROOT) and path.stat().st_size<=2<<20 and H(path.read_bytes())==record['sha256']
            private_inputs[str(path)]=record['sha256']
            suffix={'definition':'definition.json','placements':'placements.g','net':'net.bai','vertices':'vertices.bai','terrain':'terrain.dat','static':'static.json','net_057052':'net-057052.bai','vertices_057052':'vertices-057052.bai'}[key]
            guard_mounts+=['--mount',f'type=bind,source={path},target=/hold-crossarm-{suffix},readonly']
        guard_mounts+=['--mount',f'type=bind,source={source},target=/hold-crossarm-inputs.json,readonly']
    priest_inputs=None
    assert bool(args.hold_priest_inputs)==bool(args.hold_priest_sha256)
    if args.hold_priest_inputs:
        assert hold_population_sources and hold_population and no_posture_inputs and armed_hold_inputs
        source=args.hold_priest_inputs.resolve()
        assert source.is_relative_to(ROOT/'artifacts/zonego') and source.stat().st_size<=32<<10 and H(source.read_bytes())==args.hold_priest_sha256
        priest_inputs=read(source)
        assert priest_inputs['schema']=='source-qualified-hold-priest-inputs-v1' and set(priest_inputs["files"])==({"definition","static"} | ({f"{kind}_{block}" for kind in ("net","vertices") for block in ("057056","059059","056059","058058")} if priest_inputs.get("additional_placements") is True else set()))
        assert priest_inputs['files']['definition']['sha256']=='303965a574db27b4d5027c4aef943aad2e33e5dbb7ae0e1a9836b57394de9012'
        assert priest_inputs['files']['static']['sha256']=='8b74db58865477f87ef7259ed6b2267b85e319c1af61f99de1616f82bcc46940'
        private_inputs[str(source)]=args.hold_priest_sha256
        for key,record in priest_inputs['files'].items():
            path=Path(record['path']).resolve();assert path.is_relative_to(ROOT) and path.stat().st_size<=2<<20 and H(path.read_bytes())==record['sha256']
            private_inputs[str(path)]=record['sha256']
            target=f'/hold-priest-{key}.json'
            if key not in ('definition','static'):
                kind,block=key.split('_');target=f"/hold-priest-nav/{block[:3]}_{block[3:]}/{'netmission0.bai' if kind=='net' else 'vertsmission0.bai'}"
            guard_mounts += ['--mount',f'type=bind,source={path},target={target},readonly']
    solo_inputs = None
    aggressive_solo = False
    solo_population = None
    assert bool(args.solo_population_inputs) == bool(args.solo_population_sha256) == bool(args.solo_population_proof)
    assert not args.solo_population_inputs or (args.focus_scenario == 'other-roaming' and args.solo_roaming_inputs)
    assert 0 <= args.population_lua_seed <= 0xffffffff and (args.solo_population_inputs or args.population_lua_seed == 1)
    if args.solo_roaming_inputs:
        sp = args.solo_roaming_inputs.resolve()
        assert sp.is_relative_to(ROOT/'artifacts/zonego') and sp.stat().st_size <= 128 << 10
        assert H(sp.read_bytes()) == args.solo_roaming_sha256
        private_inputs[str(sp)] = args.solo_roaming_sha256
        solo_inputs = read(sp)
        aggressive_solo = args.focus_scenario == 'aggressive-roaming' or multi_ai_population
        assert solo_inputs['schema'] == ('source-qualified-aggressive-solo-roaming-scene-v1' if aggressive_solo else 'source-qualified-solo-roaming-scene-v1')
        assert not solo_inputs.get('population_idle_only', False), 'idle-only population source cannot replace a canonical encounter/return witness'
        assert (solo_inputs['owner_zone_id'], solo_inputs['spawn']['template_id']) in (((149,1598),) if aggressive_solo else ((178,3626),(149,1599),(133,551),(179,7648)))
        validate_solo_self_area_source(solo_inputs)
        if (solo_inputs['owner_zone_id'],solo_inputs['spawn']['template_id']) == (179,7648):
            assert not args.aggressive_roaming_neighbor
        assert set(solo_inputs['files']) in ({'definition','static','net','vertices','terrain'}, {'definition','static','net','vertices','terrain','placements'})
        for name, record in solo_inputs['files'].items():
            source = Path(record['path']).resolve()
            assert source.is_relative_to(ROOT / ('zones/retail-zone-server-r575' if name == 'placements' else 'artifacts/zonego')) and source.stat().st_size <= (3 << 20 if name == 'static' else 2 << 20)
            assert H(source.read_bytes()) == record['sha256']
            private_inputs[str(source)] = record['sha256']
            guard_mounts += ['--mount',f'type=bind,source={source},target=/solo-{name},readonly']
    if args.multi_guard:
        second_root = (args.second_nav_root or ROOT / 'artifacts/zonego/npc-minimal-integrated-scene/second-guard-100203-geometry').resolve()
        assert second_root.is_relative_to(ROOT / 'artifacts/zonego') and second_root.is_dir()
        second_net_sha = '185ea6b9526d27c83a8fdfe6be68c62a8313659413e8fc2b85b86bb5bffe296f'
        second_verts_sha = '986642f09249a0b3315d012e9e411fe351863e432f855b473d1df4d4898af1de'
        second_cgf_sha = '359c957cfe8c4c5d99bca34b7d8e39b0d5664efc7ef9e5247bc12101d63067f8'
        second_frame_sha = 'c3192db750fd0f96ab20f62597fffb83220385ec40d3150b130b1949e999ecff'
        second_files = {
            second_root / 'extracted/game/worlds/main_world/paths/061_059/netmission0.bai': (second_net_sha, '/guard-net-061-059.bai'),
            second_root / 'extracted/game/worlds/main_world/paths/061_059/vertsmission0.bai': (second_verts_sha, '/guard-vertices-061-059.bai'),
            second_root / 'row197/cliff_rock_a_big.cgf': (second_cgf_sha, '/guard-cliff-rock-a-big.cgf'),
            second_root / 'row197/projected-home-disc-witness.json': (second_frame_sha, '/guard-static-mesh-frames.json'),
        }
        # Bind the second mesh directly at separate RO paths: do not create
        # mount targets beneath the existing RO World asset directory, and do
        # not duplicate its shared terrain/model catalog.
        for path, (digest, target) in second_files.items():
            assert path.is_file() and path.stat().st_size <= 8 * 1024 * 1024 and H(path.read_bytes()) == digest, str(path)
            private_inputs[str(path)] = digest
            guard_mounts += ['--mount', f'type=bind,source={path},target={target},readonly']
        assert args.second_route_sha256 == '77a4eed4841aa74a8a2d55e24a735bce69b0381c320867fd06cfbaa127174f59'
        second_route = args.second_route_witness.resolve()
        assert second_route.is_relative_to(ROOT / 'artifacts/zonego') and second_route.is_file()
        assert second_route.stat().st_size <= 1024 * 1024 and H(second_route.read_bytes()) == args.second_route_sha256
        second_query = read(second_route)
        assert second_query['ConfiguredStaticSetSeparated'] and second_query['Input']['StaticSceneSHA'] == 'ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b'
        second_goal = second_query['Evidence']['Route']['Points'][-1]
        f32 = lambda x: struct.unpack('<f', struct.pack('<f', x))[0]
        assert f32(second_goal['X']) == 15637.5673828125 and f32(second_goal['Y']) == 15181.36328125
        private_inputs[str(second_route)] = H(second_route.read_bytes())
        guard_mounts += ['--mount', f'type=bind,source={second_route},target=/guard-route-second.json,readonly']
    if args.mode in ('guard-scene', 'guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world'):
        guard_mounts += ['--mount', f'type=bind,source={args.scene_static.resolve()},target=/guard-static.json,readonly']
    go_proof = args.go_proof.resolve()
    assert go_proof.is_relative_to(ROOT / 'artifacts/zonego')
    go_proof_bytes = go_proof.read_bytes()
    worker = json.loads(go_proof_bytes.decode('utf-8-sig'))
    assert worker['succeeded'] and worker['exit_code'] == 0
    if args.mode in ('guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory'):
        assert args.go_published_snapshot, 'scene routing/input reuse requires BASE blobs and all current accepted Go inputs'
    if not args.go_published_snapshot:
        assert worker['source_base_commit'] == BASE
    assert Path(worker['run_relative']).name == worker['run_relative']
    binary_directory = go_proof.parent if go_proof.parent.name == worker['run_relative'] else go_proof.parent / worker['run_relative']
    no_posture_route = None
    if no_posture_inputs:
        record = worker['hold_no_posture_result']; source = binary_directory/record['file']
        assert record['file'] == 'hold-no-posture.json' and not record['actual_actor_encounter'] and H(source.read_bytes()) == record['SHA256']
        assert worker['hold_no_posture_sources'][str(args.hold_no_posture_inputs.resolve())] == args.hold_no_posture_sha256
        no_posture_route = read(source)
        assert no_posture_route['schema'] == 'original-no-default-posture3597-source-v1' and no_posture_route['OriginalPlacementVerified']
        assert no_posture_route['Spawn']['spawner_id'] == 4859 and no_posture_route['Spawn']['template_id'] == 3597
        assert no_posture_route['DefaultPostureDefined'] is False and no_posture_route['DefaultPostureChangesExpected'] == 0
        assert not no_posture_route['ObservedActorsOrWorldEncounter'] and not no_posture_route['GameplayReady']
        assert no_posture_route['DefinitionSHA'] == no_posture_inputs['files']['definition']['sha256']
        assert no_posture_route['StaticSceneSHA'] == no_posture_inputs['files']['static']['sha256']
        private_inputs[str(source)] = record['SHA256']
        guard_mounts += ['--mount',f'type=bind,source={source},target=/hold-no-posture-route.json,readonly']
    if hold_population:
        population_record = worker['hold_population_result']
        assert population_record['file'] == 'hold-population.json' and not population_record['actual_actor_encounter']
        assert population_record['SHA256'] == hold_population['files']['route']['sha256']
        assert (binary_directory/population_record['file']).resolve() == Path(hold_population['files']['route']['path']).resolve()
    armed_hold_route=None
    if armed_hold_inputs:
        record=worker['hold_armed_no_posture_result'];source=binary_directory/record['file']
        assert record['file']=='hold-no-posture-armed.json' and not record['actual_actor_encounter'] and H(source.read_bytes())==record['SHA256']
        assert worker['hold_armed_no_posture_sources'][str(args.hold_armed_no_posture_inputs.resolve())]==args.hold_armed_no_posture_sha256
        armed_hold_route=read(source)
        assert armed_hold_route['schema']=='source10584-original-hold-ground-routes-v1' and armed_hold_route['OriginalPlacementVerified']
        assert armed_hold_route['Spawn']['spawner_id']==66016 and armed_hold_route['Spawn']['template_id']==10584
        assert armed_hold_route['DefaultPostureDefined'] is False and armed_hold_route['DefaultPostureChangesExpected']==0
        assert not armed_hold_route['ObservedActorsOrWorldEncounter'] and not armed_hold_route['GameplayReady']
        assert armed_hold_route['DefinitionSHA']==armed_hold_inputs['files']['definition']['sha256']
        assert armed_hold_route['StaticSceneSHA']==armed_hold_inputs['files']['static']['sha256']
        assert armed_hold_route['PlayerReturnPull']['BidirectionalStaticSeparation'] and len(armed_hold_route['PlayerReturnPull']['Points'])>=2
        private_inputs[str(source)]=record['SHA256']
        guard_mounts += ['--mount',f'type=bind,source={source},target=/hold-armed-no-posture-route.json,readonly']
    priest_route=None
    if priest_inputs:
        record=worker['hold_priest_result'];source=binary_directory/record['file']
        assert record['file']=='hold-priest.json' and not record['actual_actor_encounter'] and H(source.read_bytes())==record['SHA256']
        assert worker['hold_priest_sources'][str(args.hold_priest_inputs.resolve())]==args.hold_priest_sha256
        priest_route=read(source)
        assert priest_route['schema']=='source502-original-geometry-query-v1' and priest_route['OriginalPlacementVerified']
        assert priest_route['Spawn']['template_id']==502 and priest_route['Spawn']['spawner_id']==4846
        assert priest_route['Agent']['ModelID']==11 and priest_route['Agent']['ActorModelID']==2
        assert priest_route['StaticSceneSHA']==priest_inputs['files']['static']['sha256']
        assert not priest_route['ObservedActorsOrWorldEncounter'] and not priest_route['GameplayReady']
        private_inputs[str(source)]=record['SHA256']
        guard_mounts += ['--mount',f'type=bind,source={source},target=/hold-priest-route.json,readonly']
    priest_population_route=None
    if priest_inputs and priest_inputs.get('additional_placements'):
        record=worker['hold_priest_population_result'];source=binary_directory/record['file']
        assert record['file']=='hold-priest-population.json' and not record['actual_actor_encounter'] and H(source.read_bytes())==record['SHA256']
        priest_population_route=read(source)
        assert priest_population_route['schema']=='source502-additional-placement-geometry-v1'
        assert [row['Spawn']['spawner_id'] for row in priest_population_route['qualified']]==[4846,41199,41198,167879]
        assert [row['Spawn']['spawner_id'] for row in priest_population_route['rejected']]==[4865,4797]
        assert priest_population_route['DefinitionSHA']==priest_inputs['files']['definition']['sha256'] and priest_population_route['StaticSceneSHA']==priest_inputs['files']['static']['sha256']
        assert not priest_population_route['ObservedActorsOrWorldEncounter'] and not priest_population_route['GameplayReady']
        private_inputs[str(source)]=record['SHA256']
        guard_mounts += ['--mount',f'type=bind,source={source},target=/hold-priest-population-route.json,readonly']
    crossarm_route=None
    if crossarm_inputs:
        record=worker['hold_crossarm_result'];source=binary_directory/record['file']
        assert record['file']=='hold-crossarm.json' and not record['actual_actor_encounter'] and H(source.read_bytes())==record['SHA256']
        assert worker['hold_crossarm_sources'][str(args.hold_crossarm_inputs.resolve())]==args.hold_crossarm_sha256
        crossarm_route=read(source)
        assert crossarm_route['schema']=='source7669-original-hold-ground-routes-v1' and crossarm_route['OriginalPlacementVerified']
        assert crossarm_route['Spawn']['template_id']==7669 and crossarm_route['Spawn']['spawner_id']==32643
        assert crossarm_route['DefaultPostureDefined'] is True and crossarm_route['DefaultAnimActionID']==50 and crossarm_route['DefaultPostureSetID']==5
        assert crossarm_route['DefinitionSHA']==crossarm_inputs['files']['definition']['sha256'] and crossarm_route['StaticSceneSHA']==crossarm_inputs['files']['static']['sha256']
        assert crossarm_route['PlayerReturnPull']['BidirectionalStaticSeparation'] and len(crossarm_route['PlayerReturnPull']['Points'])>=2
        assert not crossarm_route['ObservedActorsOrWorldEncounter'] and not crossarm_route['GameplayReady']
        private_inputs[str(source)]=record['SHA256']
        guard_mounts+=['--mount',f'type=bind,source={source},target=/hold-crossarm-route.json,readonly']
    crossarm_population_route=None
    if crossarm_inputs and crossarm_inputs.get('additional_placements'):
        record=worker['hold_crossarm_population_result'];source=binary_directory/record['file']
        assert record['file']=='hold-crossarm-population.json' and not record['actual_actor_encounter'] and H(source.read_bytes())==record['SHA256']
        crossarm_population_route=read(source)
        assert crossarm_population_route['schema']=='source7669-original-population-geometry-v1' and crossarm_population_route['OriginalPlacementVerified'] and crossarm_population_route['SharedEnvironmentVerified']
        assert [row['Spawn']['spawner_id'] for row in crossarm_population_route['qualified']]==[32643,32641] and crossarm_population_route['rejected']==[]
        assert crossarm_population_route['DefinitionSHA']==crossarm_inputs['files']['definition']['sha256'] and crossarm_population_route['StaticSceneSHA']==crossarm_inputs['files']['static']['sha256']
        assert not crossarm_population_route['ObservedActorsOrWorldEncounter'] and not crossarm_population_route['GameplayReady']
        private_inputs[str(source)]=record['SHA256']
        guard_mounts+=['--mount',f'type=bind,source={source},target=/hold-crossarm-population-route.json,readonly']
    armed_population_route=None
    if armed_hold_inputs and armed_hold_inputs.get('additional_placements'):
        assert crossarm_inputs and crossarm_population_route
        for key,other in (('population_static','static'),('net_057052','net_057052'),('vertices_057052','vertices_057052')):
            assert armed_hold_inputs['files'][key]['sha256']==crossarm_inputs['files'][other]['sha256']
        record=worker['hold_armed_no_posture_population_result'];source=binary_directory/record['file']
        assert record['file']=='hold-armed-no-posture-population.json' and not record['actual_actor_encounter'] and H(source.read_bytes())==record['SHA256']
        assert worker['hold_armed_no_posture_sources'][str(args.hold_armed_no_posture_inputs.resolve())]==args.hold_armed_no_posture_sha256
        armed_population_route=read(source)
        assert armed_population_route['schema']=='source10584-original-population-geometry-v1' and armed_population_route['OriginalPlacementVerified'] and armed_population_route['SharedPhysicalSourceVerified'] and armed_population_route['DifferentStateEnvironmentsVerified']
        assert armed_population_route['DefinitionSHA']==armed_hold_inputs['files']['definition']['sha256'] and armed_population_route['PlacementSHA']==armed_hold_inputs['files']['placements']['sha256']
        base_variant,refined=armed_population_route['variants']
        assert base_variant['StaticSceneSHA']==armed_hold_inputs['files']['static']['sha256'] and refined['StaticSceneSHA']==armed_hold_inputs['files']['population_static']['sha256']
        assert [row['Spawn']['spawner_id'] for row in refined['qualified']]==[66016,66020,66018] and refined['rejected']==[]
        assert not armed_population_route['ObservedActorsOrWorldEncounter'] and not armed_population_route['GameplayReady']
        private_inputs[str(source)]=record['SHA256']
        guard_mounts+=['--mount',f'type=bind,source={source},target=/hold-armed-no-posture-population-route.json,readonly']
    if multi_ai_population:
        assert hold_population and armed_population_route and priest_population_route and crossarm_population_route, 'combined population requires the full accepted12 hold source roster'
    defined_hold = None
    if args.hold_defined_fist3_inputs:
        defined_hold, defined_certificate, defined_sources, defined_assets, _ = load_hold_defined_fist3_inputs(args.hold_defined_fist3_inputs, args.hold_defined_fist3_sha256)
        assert worker['hold_defined_fist3_sources'] == {str(p):h for p,h in defined_sources.items()}
        qualified_points=set()
        cases=[('geometry_inputs','hold_defined_fist3_result','hold-defined-fist3.json')]
        if 'geometry133_inputs' in defined_hold['files']:
            cases.append(('geometry133_inputs','hold_defined_fist3_133_result','hold-defined-fist3-133.json'))
        private_inputs.update({str(p):h for p,h in defined_sources.items()})
        for input_key,result_key,name in cases:
            record=worker[result_key];witness_path=binary_directory/record['file']
            assert record['file']==name and not record['actual_actor_encounter'] and H(witness_path.read_bytes())==record['SHA256']
            witness=read(witness_path);source_input=read(Path(defined_hold['files'][input_key]['path']))
            qualified_points.update((source_input['Placements']['sha256'],row['SpawnerID']) for row in witness['Candidates']
                if row['HomeSeparated'] and any(p['Passed'] for p in row['Routes']))
            assert witness['ActorsSimulated']==0 and not witness['WorldEncounter'] and not witness['GameplayReady']
            private_inputs[str(witness_path)]=record['SHA256']
        expected_points={(g.get('PlacementsSHA',defined_certificate.get('PlacementsSHA')),s['spawner_id']) for g in defined_certificate['Groups'] for s in g['Spawns']}
        assert expected_points==qualified_points
        helper = REPO/'Scripts/RunAa10ZoneGoAutonomyProof.py'
        private_inputs[str(helper)] = H(helper.read_bytes())
        for digest, source in defined_assets.items():
            guard_mounts += ['--mount', f"type=bind,source={source['path']},target=/hold-defined-fist3/{digest},readonly"]
        qualification_path = Path(defined_hold['files']['qualification']['path']).resolve()
        guard_mounts += ['--mount', f'type=bind,source={qualification_path},target=/hold-defined-fist3-qualification.json,readonly']
    solo_route = None
    if solo_inputs:
        record = worker['solo_roaming_result']
        assert record['file'] == 'solo-roaming.json' and not record['actual_actor_encounter']
        source = binary_directory / record['file']
        assert source.is_file() and source.stat().st_size <= 2 << 20 and H(source.read_bytes()) == record['SHA256']
        private_inputs[str(source)] = record['SHA256']
        solo_route = read(source)
        assert solo_route['schema'] == ('source1598-original-roaming-ground-routes-v1' if aggressive_solo else 'shared-solo-original-roaming-ground-routes-v1')
        assert same_spawn_descriptor(solo_route['Spawn'], solo_inputs['spawn']) and solo_route['OwnerZoneID'] == solo_inputs['owner_zone_id']
        assert solo_route['StaticSceneSHA'] == solo_inputs['files']['static']['sha256']
        assert len(solo_route['Reports']) == (25 if aggressive_solo else 3) and not solo_route['ObservedActorsOrWorldEncounter']
        validate_solo_self_area_witness(solo_inputs, solo_route)
        if aggressive_solo:
            assert record.get('acquisition_family') == 'aggressive-near' and solo_route['schema'] == 'source1598-original-roaming-ground-routes-v1'
            assert solo_route['accepted'] == 25 and solo_route['OriginalPlacementVerified'] and solo_route['PlayerPursuit']['BidirectionalStaticSeparation'] and solo_route['PlayerPursuit']['DirectConservativeEnclosureOverlap']
        if args.aggressive_roaming_neighbor:
            neighbor = solo_route['MixedNeighbor']
            assert neighbor['JSONRoundtripPrepared'] and neighbor['OriginalPlacementVerified'] and neighbor['SharedImmutableStatic'] and neighbor['SeparateControllersAndStreams']
            assert neighbor['PopulationIdleOnly'] and neighbor['PlayerReturnPull'] is None and not neighbor['ObservedActorsOrWorldEncounter']
            assert neighbor['Spawn']['template_id']==1599 and neighbor['Spawn']['spawner_id']==36555 and neighbor['Spawn']['spawner_type']==1575
            neighbor_definition = REPO/'AAEmu.ZoneGo/internal/entity/testdata/solo-roaming-model10-basic4-source.v1.json'
            assert H(neighbor_definition.read_bytes())==neighbor['DefinitionSHA']=='44516415214cdf31078c62fa7ab2563e49c58712699dbce1742dd92882b7cbef'
            private_inputs[str(neighbor_definition)] = neighbor['DefinitionSHA']
            guard_mounts += ['--mount',f'type=bind,source={neighbor_definition},target=/solo-neighbor-definition,readonly']
        guard_mounts += ['--mount',f'type=bind,source={source},target=/solo-roaming-route.json,readonly']
    if source137_setup is not None:
        setup_record=worker['source137_corridor_result']
        assert setup_record['file']=='route137.json' and setup_record['SHA256']==source137_setup_sha and not setup_record['actual_actor_encounter']
        assert (binary_directory/setup_record['file']).resolve()==args.route_witness.resolve()
    if second_motion is not None:
        second_record = worker['source142_corridor_result']
        assert second_record['file']=='route142.json' and not second_record['actual_actor_encounter']
        assert second_record['SHA256']==second_motion['files']['route']['sha256']
        assert (binary_directory/second_record['file']).resolve()==Path(second_motion['files']['route']['path']).resolve()
    if roaming3497 is not None:
        roaming_record=worker['roaming3497_result']
        assert roaming_record['SHA256']==roaming3497['files']['route']['sha256']
        assert (binary_directory/roaming_record['file']).resolve()==Path(roaming3497['files']['route']['path']).resolve()

    if args.solo_population_inputs:
        pop_path = args.solo_population_inputs.resolve()
        proof_path = args.solo_population_proof.resolve()
        assert pop_path.is_relative_to(ROOT/'artifacts/zonego') and proof_path.is_relative_to(ROOT/'artifacts/zonego')
        assert pop_path.stat().st_size <= 128 << 10 and proof_path.stat().st_size <= 512 << 10
        assert H(pop_path.read_bytes()) == args.solo_population_sha256
        pop = read(pop_path); population_proof = read(proof_path)
        ground_population = validate_solo_population_pair(solo_inputs,pop)
        assert population_proof['succeeded'] and (args.go_published_snapshot or population_proof['source_base_commit'] == BASE)
        assert population_proof['source_sha256'] == worker['source_sha256'] and population_proof['CLI_ELF_SHA256'] == worker['CLI_ELF_SHA256']
        assert population_proof['solo_roaming_sources'][str(pop_path)] == args.solo_population_sha256
        assert all(H(Path(p).read_bytes()) == h for p,h in population_proof['solo_roaming_sources'].items())
        record = population_proof['solo_roaming_result']
        assert record['population_idle_only'] and not record['actual_actor_encounter'] and record['file'] == 'solo-roaming.json'
        run_name = population_proof['run_relative']; assert Path(run_name).name == run_name
        witness_path = (proof_path.parent if proof_path.parent.name == run_name else proof_path.parent/run_name)/record['file']
        assert H(witness_path.read_bytes()) == record['SHA256']
        witness = read(witness_path)
        validate_solo_self_area_witness(pop,witness)
        assert witness['PopulationIdleOnly'] and witness['OriginalPlacementVerified'] and witness['PlayerReturnPull'] is None
        assert same_spawn_descriptor(witness['Spawn'], pop['spawn']) and witness['OwnerZoneID'] == pop['owner_zone_id'] and len(witness['Reports']) == 3
        assert witness['StaticSceneSHA'] == pop['files']['static']['sha256'] and not witness['ObservedActorsOrWorldEncounter']
        solo_population = dict(input=pop, witness=witness,ground=ground_population,area_cohort=bool(solo_inputs.get('source_cohort')))
        if ground_population:
            for key,record in pop['files'].items():
                path=Path(record['path']).resolve()
                assert path.is_relative_to(ROOT/('zones/retail-zone-server-r575' if key=='placements' else 'artifacts/zonego'))
                assert path.stat().st_size <= (3<<20 if key=='static' else 2<<20) and H(path.read_bytes())==record['sha256']
                guard_mounts += ['--mount',f'type=bind,source={path},target=/solo-population-{key},readonly']
        for path in (pop_path, proof_path, witness_path): private_inputs[str(path)] = H(path.read_bytes())
        private_inputs.update(population_proof['solo_roaming_sources'])
        guard_mounts += ['--mount',f'type=bind,source={witness_path},target=/solo-population-route.json,readonly']
    binary = binary_directory / 'zoneworker'
    assert binary.resolve().is_relative_to(ROOT / 'artifacts/zonego')
    assert H(binary.read_bytes()) == worker['CLI_ELF_SHA256']
    go_sources = worker['source_sha256']
    assert all(p.startswith('AAEmu.ZoneGo/') and '..' not in Path(p).parts for p in go_sources)
    if args.go_current_frozen_source:
        assert worker['source_base_commit'] == BASE
        go_overlays = worker['own_overlays']
        assert isinstance(go_overlays, dict) and go_overlays
        assert all(p in go_sources and go_sources[p] == h for p, h in go_overlays.items())
        # Current source is authoritative only when every difference from the
        # published BASE (including new files) was an explicit compiler overlay.
        raw = subprocess.check_output(['git', 'cat-file', '--batch'], cwd=REPO,
            input=''.join(BASE + ':' + p + '\n' for p in go_sources).encode())
        cursor = 0
        for path, expected in go_sources.items():
            end = raw.index(b'\n', cursor); header = raw[cursor:end].split(); cursor = end + 1
            if len(header) == 2 and header[1] == b'missing':
                assert go_overlays.get(path) == expected, path
            else:
                assert len(header) == 3 and header[1] == b'blob', path
                size = int(header[2]); compiled_base = raw[cursor:cursor + size]; cursor += size
                assert raw[cursor:cursor + 1] == b'\n'; cursor += 1
                if H(compiled_base) != expected:
                    assert go_overlays.get(path) == expected, path
        assert cursor == len(raw)
    def verify_go_snapshot():
        if not args.go_published_snapshot:
            return all(H(repo_path(p).read_bytes()) == s for p, s in go_sources.items())
        # Verify the accepted compiler input bytes against the published base,
        # not a concurrently evolving Go working tree. The ELF is reused RO.
        assert all(p.startswith('AAEmu.ZoneGo/') and '..' not in Path(p).parts for p in go_sources)
        raw = subprocess.check_output(['git', 'cat-file', '--batch'], cwd=REPO,
            input=''.join(BASE + ':' + p + '\n' for p in go_sources).encode())
        cursor = 0
        for path, expected in go_sources.items():
            end = raw.index(b'\n', cursor); header = raw[cursor:end].split()
            assert len(header) == 3 and header[1] == b'blob', path
            size = int(header[2]); cursor = end + 1; data = raw[cursor:cursor + size]
            assert len(data) == size and H(data) == expected, path
            cursor += size; assert raw[cursor:cursor + 1] == b'\n'; cursor += 1
        return cursor == len(raw)
    assert verify_go_snapshot()
    go_current_differences_before = [p for p, s in go_sources.items() if H(repo_path(p).read_bytes()) != s]
    if args.mode in ('guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world'):
        assert not go_current_differences_before, 'routing proof excludes divergent current Go WIP'

    assert H(catalog_path.read_bytes()) == catalog_expected
    freeze_bytes = args.csharp_freeze.read_bytes()
    declared = json.loads(freeze_bytes.decode('utf-8-sig'))
    assert declared['base_head'] == BASE
    overlays = {}
    declared_dependencies = {}
    freeze_inputs = [(args.csharp_freeze.resolve(), freeze_bytes)]
    for extra in args.additional_csharp_freeze:
        raw = extra.read_bytes(); entry = json.loads(raw.decode('utf-8-sig'))
        assert entry['base_head'] == BASE
        freeze_inputs.append((extra.resolve(), raw))
    for _, raw in freeze_inputs:
        entry = json.loads(raw.decode('utf-8-sig'))
        for path, digest in entry['source_hashes'].items():
            if path.endswith('.cs') or path in ('AAEmu.WorldServer/AAEmu.World/AAEmu.World.csproj', 'AAEmu.ZoneGo/internal/entity/testdata/hold-position-defined-fist3-source.v1.json','AAEmu.ZoneGo/internal/entity/testdata/solo-roaming-ground-basic3-source.v1.json'):
                assert path not in overlays or overlays[path] == digest
                overlays[path] = digest
        for path, digest in entry.get('dependency_source_hashes', {}).items():
            assert path not in declared_dependencies or declared_dependencies[path] == digest
            declared_dependencies[path] = digest
    assert 1 <= len(overlays) <= 32 and FOREIGN_HANDLER not in overlays
    assert all(p.startswith(('AAEmu.Game/', 'AAEmu.WorldServer/', 'Tools/AA10GoWorldCaptureScheduleProbe/')) or
        (args.mode == 'guard-world-mutations' and p == WORLD_GATE_LINK) or
        (args.mode == 'guard-main-world' and args.application_bootstrap and p in ('AAEmu.Commons/Utils/AAPak/AAPak.cs','AAEmu.ZoneGo/internal/entity/testdata/hold-position-defined-fist3-source.v1.json','AAEmu.ZoneGo/internal/entity/testdata/solo-roaming-ground-basic3-source.v1.json'))
        for p in overlays)
    assert all(H(repo_path(p).read_bytes()) == h for p, h in overlays.items())
    assert all(H(repo_path(p).read_bytes()) == h for p, h in declared_dependencies.items())
    tool_directory = REPO / 'Tools/AA10GoWorldCaptureScheduleProbe'
    own = sorted(p.relative_to(REPO).as_posix() for p in tool_directory.iterdir()
                 if p.is_file() and p.suffix.lower() in ('.cs', '.csproj', '.config'))
    assert 'Tools/AA10GoWorldCaptureScheduleProbe/Program.cs' in own
    # Reuse the existing real-TCP frontend probe for the persistent host's TX
    # regression. Compile it against these same production project inputs.
    frontend_inputs = []
    if args.mode == 'guard-main-world' and (not args.application_bootstrap_only or args.level_read_control):
        frontend_inputs = ['Tools/AA10GoPrivateFrontendProbe/' + name for name in (
            'Program.cs', 'AimRead.cs', 'LevelRead.cs', 'AA10GoPrivateFrontendProbe.csproj', 'NuGet.Config')]
        frontend_inputs.append('AAEmu.ZoneGo/internal/wire/testdata/player-fixtures.json')
        frontend_inputs.append('AAEmu.ZoneGo/internal/wire/testdata/scene-aim-pair-lab.json')
        frontend_inputs.append('AAEmu.ZoneGo/internal/wire/testdata/scene-level-pair-lab.json')
        own += frontend_inputs
        own.sort()
    frozen = {p: H(repo_path(p).read_bytes()) for p in [*own, *overlays, *declared_dependencies, *LINKS]}
    linked_compiled = {}
    linked_base_hashes = {}
    linked_overlays = {}
    for link in LINKS:
        linked_base = subprocess.check_output(['git', 'show', BASE + ':' + link], cwd=REPO)
        linked_base_hashes[link] = H(linked_base)
        if args.mode == 'guard-world-mutations' and link == WORLD_GATE_LINK:
            # One named Tool adapter consumes the real synchronous World gate.
            # Its explicit overlay hash is required by the same source freeze.
            assert link in overlays and H(repo_path(link).read_bytes()) == overlays[link]
            linked_overlays[link] = overlays[link]
            linked_compiled[link] = overlays[link]
            continue
        if args.mode == 'guard-scene' and link in SCENE_LINK_OVERLAYS:
            # Two named, reviewed Tool-only changes: H6 Hello observation and
            # explicit scene count budgets. No generic WIP link acceptance.
            linked_overlays[link] = H(repo_path(link).read_bytes())
            linked_compiled[link] = linked_overlays[link]
            continue
        # Compile the immutable published blob. A working CRLF checkout can
        # differ from its LF Git blob; preserve both identities and permit
        # only that exact line-ending distinction, never a code delta.
        assert repo_path(link).read_bytes().replace(b'\r\n', b'\n') == linked_base.replace(b'\r\n', b'\n')
        linked_compiled[link] = H(linked_base)
    foreign_before = read(ROOT / 'artifacts/zonego/temporal/foreign-files-before-commit.json')
    assert len(foreign_before) == 58 and not set(foreign_before).intersection([*own, *overlays, *linked_overlays])
    assert all(H(repo_path(p).read_bytes()) == s for p, s in foreign_before.items())
    archive = subprocess.check_output(['git', 'archive', '--format=tar', BASE,
        'Directory.Build.props', 'Directory.Packages.props', 'AAEmu.Commons',
        'AAEmu.Game', 'AAEmu.WorldServer', *LINKS, *(['SQL'] if args.application_bootstrap else [])], cwd=REPO)
    assert len(archive) <= 64 * 1024 * 1024
    files = {}
    with tarfile.open(fileobj=io.BytesIO(archive)) as source:
        for member in source:
            if member.isfile():
                assert not member.name.startswith('/') and '..' not in Path(member.name).parts
                files[member.name] = source.extractfile(member).read()
    handler_base_sha = H(files[FOREIGN_HANDLER])
    assert all(H(files[p]) == s for p, s in linked_base_hashes.items())
    for p in [*own, *overlays, *linked_overlays]:
        files[p] = repo_path(p).read_bytes()
    bootstrap_sources = {}
    if args.application_bootstrap:
        for path, compiled in files.items():
            if path.startswith('SQL/'):
                current = repo_path(path).read_bytes()
                assert current.replace(b'\r\n', b'\n') == compiled.replace(b'\r\n', b'\n'), path
                bootstrap_sources[path] = H(current)
                frozen[path] = H(current)
    assert all(H(files[p]) == s for p, s in linked_compiled.items())
    dependency_compiled = {}
    dependency_eol_only = []
    for path, declared_sha in declared_dependencies.items():
        # A working dependency hash is not proof of the compiler input. Never
        # import WIP implicitly: body changes require an explicit overlay.
        assert path in files, 'declared dependency absent from compiler context: ' + path
        compiled = files[path]
        working = repo_path(path).read_bytes()
        assert H(working) == declared_sha
        if H(compiled) != declared_sha:
            assert compiled.replace(b'\r\n', b'\n') == working.replace(b'\r\n', b'\n'), \
                'declared dependency body differs from compiler input; require explicit source_hashes overlay: ' + path
            dependency_eol_only.append(path)
        dependency_compiled[path] = H(compiled)
    assert H(files[FOREIGN_HANDLER]) == handler_base_sha
    data = io.BytesIO()
    with tarfile.open(fileobj=data, mode='w:') as target:
        for name, value in sorted(files.items()):
            member = tarfile.TarInfo(name)
            member.size = len(value)
            member.mode = 0o644
            member.mtime = 0
            target.addfile(member, io.BytesIO(value))
    context = data.getvalue()
    assert len(context) <= 64 * 1024 * 1024
    run = OUT / dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ')
    run.mkdir()
    application = None
    reused_application_path = None
    if args.application_bootstrap:
        assert args.full_compact and args.client_pak
        compact = args.full_compact.resolve()
        pak = args.client_pak.resolve()
        assert compact == (ROOT / 'data/sqlite/runtime/compact.sqlite3').resolve()
        assert compact.is_file() and compact.stat().st_size == 552178688
        compact_sha = H(compact.read_bytes())
        assert compact_sha == 'fb9273ae82f69fafcf5ff94e2ff95d7bbcb29a3ad3f6502caf05713251bafdaf'
        assert pak == (ROOT / 'client/ArcheAge-Returns-10.0.2.13-r575/game_pak').resolve()
        assert pak.is_file() and pak.stat().st_size == 68963258880
        pak_identity = (pak.stat().st_size, pak.stat().st_mtime_ns)
        accepted_author = read(OUT / 'validation-main0-production-host-author.json')
        assert accepted_author['accepted'] and not accepted_author['blockers']
        runtime_source = OUT / 'run-20261208T120843021624Z/guard-main-world/runtime-capture.json'
        runtime_ref = runtime_source.relative_to(ROOT).as_posix()
        assert H(runtime_source.read_bytes()) == accepted_author['artifact_hashes'][runtime_ref]
        runtime = read(runtime_source)
        runtime['normal_endpoint'] = '127.0.0.1:28410'
        runtime['actor_endpoint'] = '127.0.0.1:28412'
        static137_inputs = {}
        if not args.skill_families:
            # Install the accepted original source in the EXISTING Scene owner.
            # Sparse reads are hash-checked and passed only in the RAM context;
            # no game_pak copy, extra service or alternate worker is created.
            static137 = {}
            with pak.open('rb') as original:
                for name, offset, size, digest in (
                    ('obstacle.cgf', 37680892416, 234440, '359c957cfe8c4c5d99bca34b7d8e39b0d5664efc7ef9e5247bc12101d63067f8'),
                    ('object.dat', 64744966656, 539137, '91270047979873596b7fb331a69d0724810d682d8a990b03fc746090d56e7871'),
                    ('netmission0.bai',67195799552,238716,'3d96b098c8cfb072cb1f9edf8590cfcd175a3c62c7ac8e81da72150a0580b8c8'),
                    ('vertsmission0.bai',67196038656,20520,'9241f45e471989b5f65056a41787b00ccb3dd5c16adfc2a04847f3b97ca36ceb')):
                    original.seek(offset)
                    body = original.read(size)
                    assert len(body) == size and H(body) == digest
                    static137[name] = body
                    static137_inputs[name] = dict(offset=offset, bytes=size, SHA256=digest)
            for name, relative, digest in (
                ('material.mtl', 'AAEmu.ZoneGo/internal/geometry/testdata/aa10-obstacle-material-source.mtl', 'f242cdc39dde57f02a32a059805188fc430ba7f7f4d7dad17e0f77a1c12d560b'),
                ('surfaces.xml', 'AAEmu.ZoneGo/internal/geometry/testdata/aa10-obstacle-surface-source.xml', '806662e89eafa0d7abf9167bccdb52e8ed6a7ec969ad84e4b4fc56362ae4881a')):
                source = repo_path(relative)
                body = source.read_bytes()
                assert H(body) == digest
                static137[name] = body
                private_inputs[str(source)] = digest
                static137_inputs[name] = dict(source=relative, bytes=len(body), SHA256=digest)
            source_context = io.BytesIO(context)
            with tarfile.open(fileobj=source_context, mode='a') as target:
                for name, body in static137.items():
                    member = tarfile.TarInfo('inputs/static137/' + name)
                    member.size, member.mode, member.mtime = len(body), 0o644, 0
                    target.addfile(member, io.BytesIO(body))
            context = source_context.getvalue()
            assert len(context) <= 64 * 1024 * 1024
            runtime['scene']['fresh_static_part137'] = dict(Cell='/src/inputs/static137/object.dat', CGF='/src/inputs/static137/obstacle.cgf',
                Material='/src/inputs/static137/material.mtl', Surfaces='/src/inputs/static137/surfaces.xml')
        if source137_setup is not None:
            setup_input=source137_setup['Input']
            assert setup_input['PathBlock']==[60,58] and setup_input['TerrainCell']==[15,14] and setup_input['ZoneOrigin']==[14336,13312,0]
            nav=runtime['scene']['navigation']
            nav['netmission']=dict(path='/src/inputs/static137/netmission0.bai',sha256=setup_input['NetSHA'])
            nav['vertices']=dict(path='/src/inputs/static137/vertsmission0.bai',sha256=setup_input['VertexSHA'])
            nav['path_block']=[60,58]
            nav['goals']=[dict(spawner_id=100200,X=setup_input['Goal'][0],Y=setup_input['Goal'][1])]
            assert len(runtime['zones'])==1 and len(runtime['zones'][0]['expected_npc_spawns'])==1
            desc=runtime['zones'][0]['expected_npc_spawns'][0]
            desc.update(x=setup_input['Start'][0]-14336,y=setup_input['Start'][1]-13312,z=setup_input['Start'][2])
            assert desc['template_id']==8172 and desc['scale']==setup_input['Scale']
        if args.skill_families:
            # The existing optional Scene configuration is absent for this
            # execution/lifecycle control. H4, original World and Game TCP stay
            # live; no autonomous Basic/AI journey is claimed for this run.
            runtime.pop('scene')
        if args.multi_guard:
            assert len(runtime['zones']) == 1 and runtime['zones'][0]['capacity'] == 2
            runtime['zones'][0]['capacity'] = 4
            second_spawn = dict(runtime['zones'][0]['expected_npc_spawns'][0])
            second_spawn.update(spawner_id=100203, spawner_type=9075, template_id=8172, scale=1.05,
                x=1294.48, y=1872.8, z=120.696, heading=0.645773)
            runtime['zones'][0]['expected_npc_spawns'].append(second_spawn)
            runtime['scene']['navigation']['goals'].append(dict(spawner_id=100203, X=second_goal['X'], Y=second_goal['Y']))
            runtime['scene']['navigation']['additional_blocks'] = [dict(
                netmission=dict(path='/guard-net-061-059.bai', sha256=second_net_sha),
                vertices=dict(path='/guard-vertices-061-059.bai', sha256=second_verts_sha),
                path_block=[61, 59], spawner_ids=[100203])]
            runtime['scene']['static_mesh_projections'] = [dict(
                cgf=dict(path='/guard-cliff-rock-a-big.cgf', sha256=second_cgf_sha),
                frames=dict(path='/guard-static-mesh-frames.json', sha256=second_frame_sha),
                spec=dict(SceneSHA256=runtime['scene']['static_source']['sha256'], CGFSHA256=second_cgf_sha,
                    BlobSHA256='d6bdf9c857078488b3cef2376df4b33cc490eedcd7b096bbdfdcfe8821c3f5f8',
                    FrameSourceSHA256=second_frame_sha, Binding=[197, 33, 35, 34, 0], Vertices=967, Triangles=1724))]
        if args.npc_death_respawn:
            runtime['scene']['death_respawn'] = True
        if args.two_zones:
            assert source137_setup is not None and len(runtime['zones'])==1
            # Composition/authority prerequisite only:142 has real original
            # World poses/H4 but NO Scene until its static source is qualified.
            # Its missing physics cannot become implicit collision clearance.
            runtime['zones'][0]['scene']=runtime.pop('scene')
            second_assignment=dict(runtime['zones'][0])
            second_assignment.pop('scene')
            second_assignment.update(owner_zone_id=142,spatial_zone_id=142)
            second_descriptor=dict(desc)
            pos=second_zone['NPC_local_descriptor']
            second_descriptor.update(spawner_id=100203,x=pos[0],y=pos[1],z=pos[2])
            second_assignment['expected_npc_spawns']=[second_descriptor]
            if second_motion is not None:
                second_scene = json.loads(json.dumps(runtime['zones'][0]['scene']))
                second_scene.pop('fresh_static_part137', None)
                second_scene.pop('static_mesh_projections', None)
                second_scene['static_source'] = dict(path='/guard-static142.json',sha256=second_motion['files']['static']['sha256'])
                second_scene['static_spec'] = dict(SHA256=second_motion['files']['static']['sha256'],Records=1757,Parts=2858,
                    WorldMin=dict(X=14336,Y=14336),WorldMax=dict(X=15360,Y=15360),QueryEntityMask=0x10107)
                if second_motion.get('part_selection_profile'):
                    second_scene['static_spec']['PartSelectionProfile']=second_motion['part_selection_profile']
                navigation = second_scene['navigation']
                navigation.update(netmission=dict(path='/guard-net142.bai',sha256=second_motion['files']['net']['sha256']),
                    vertices=dict(path='/guard-vertices142.bai',sha256=second_motion['files']['vertices']['sha256']),
                    terrain=dict(path='/guard-height142.dat',sha256=second_motion['files']['terrain']['sha256']),
                    path_block=[56,58],terrain_cell=[14,14],goals=[dict(spawner_id=100203,X=second_query['Input']['Goal'][0],Y=second_query['Input']['Goal'][1])])
                navigation.pop('additional_blocks',None)
                second_assignment['scene']=second_scene
            runtime['zones'].append(second_assignment)
        if roaming3497 is not None:
            # Same179 owner, immutable source142 static cell and terrain, but the
            # original3497 nav block. No cloned physical cell or relocated NPC.
            root_assignment=runtime['zones'][0]
            root_assignment['capacity']=4
            root_assignment['expected_npc_spawns'].append(roaming3497['spawn'])
            roaming_scene=json.loads(json.dumps(second_scene))
            roaming_scene.update(policy='world-single-damage-roaming3497-lab-v1' if args.reactive_roaming3497 else 'world-idle-roaming3497-lab-v1',
                basic_skill_id=2 if args.reactive_roaming3497 else 0,basic_max_range=4 if args.reactive_roaming3497 else 0,
                roaming=dict(idle_source=dict(path='/roaming-idle3497.json',sha256=roaming3497['files']['idle']['sha256']),lua_seed=1,cry_seed=1))
            roaming_scene['navigation'].update(netmission=dict(path='/roaming-net3497.bai',sha256=roaming3497['files']['net']['sha256']),
                vertices=dict(path='/roaming-verts3497.bai',sha256=roaming3497['files']['vertices']['sha256']),
                path_block=[59,58],goals=[dict(spawner_id=27103,X=rq['Idle'][0],Y=rq['Idle'][1])])
            root_assignment['spawn_scenes']=[dict(spawner_id=27103,scene=roaming_scene)]
            if args.roaming_death_respawn:
                roaming_scene['death_respawn'] = True
        if hold_inputs:
            root_assignment = runtime['zones'][0]
            root_assignment['capacity'] = 5
            root_assignment['expected_npc_spawns'].append(hold_inputs['spawn'])
            hold_scene = json.loads(json.dumps(second_scene))
            hold_scene.update(policy='world-damage-hold-position3484-lab-v1',basic_skill_id=2,basic_max_range=4,
                hold_position=dict(definition=dict(path='/hold-position-definition.json',sha256=hold_inputs['files']['definition']['sha256']),
                    placements=dict(path='/hold-position-placements.g',sha256=hold_inputs['files']['placements']['sha256'])))
            hold_scene['navigation'].update(netmission=dict(path='/roaming-net3497.bai',sha256=roaming3497['files']['net']['sha256']),
                vertices=dict(path='/roaming-verts3497.bai',sha256=roaming3497['files']['vertices']['sha256']),path_block=[59,58],
                goals=[dict(spawner_id=4795,X=hq['Idle'][0],Y=hq['Idle'][1])])
            if hold_population:
                root_assignment['capacity'] = 8
                # Five original NPCs plus the canonical Player workload share
                # this owner's facts table. Empty threat still needs a baseline.
                runtime['world_threat_facts_limits']['max_owners'] = 8
                root_assignment['expected_npc_spawns'].extend(hold_population['spawns'])
                hold_scene['policy'] = 'world-damage-hold-position-basic4-lab-v1'
                hold_scene['static_source'] = dict(path='/hold-population-static.json',sha256=hold_population['files']['static']['sha256'])
                hold_scene['static_spec']['SHA256'] = hold_population['files']['static']['sha256']
                hold_scene['navigation']['goals'] = [dict(spawner_id=p['spawner_id'],X=home[0],Y=home[1]) for p,home in zip(pq['Spawns'],pq['Homes'])]
                for p in hold_population['spawns']:
                    root_assignment['spawn_scenes'].append(dict(spawner_id=p['spawner_id'],scene=hold_scene))
            root_assignment['spawn_scenes'].append(dict(spawner_id=4795,scene=hold_scene))
            if args.focus_scenario == 'hold-lifecycle' and not armed_hold_inputs:
                assert hq['OriginalRespawnDelaySeconds'] == 45
                hold_scene['death_respawn'] = True
        if no_posture_inputs:
            root_assignment = runtime['zones'][0]
            root_assignment['capacity'] = 8
            runtime['world_threat_facts_limits']['max_owners'] = 8
            p = no_posture_route['Spawn']
            root_assignment['expected_npc_spawns'].append(p)
            no_posture_scene = json.loads(json.dumps(root_assignment['scene']))
            no_posture_scene.update(policy='world-hold-no-default-posture3597-lab-v1',basic_skill_id=2,basic_max_range=3,death_respawn=False,
                hold_position=dict(definition=dict(path='/hold-no-posture-definition.json',sha256=no_posture_inputs['files']['definition']['sha256']),
                    placements=dict(path='/hold-position-placements.g',sha256=hold_inputs['files']['placements']['sha256'])),
                static_source=dict(path='/hold-no-posture-static.json',sha256=no_posture_inputs['files']['static']['sha256']))
            # Retain all580 records/1024 broad parts; the guard's optional1412
            # refinement grants no clearance for this new source scene.
            no_posture_scene.pop('fresh_static_part137',None)
            no_posture_scene.pop('static_mesh_projections',None)
            no_posture_scene['navigation'].update(netmission=dict(path='/hold-no-posture-net.bai',sha256=no_posture_inputs['files']['net']['sha256']),
                vertices=dict(path='/hold-no-posture-vertices.bai',sha256=no_posture_inputs['files']['vertices']['sha256']),
                terrain=dict(path='/hold-no-posture-terrain.dat',sha256=no_posture_inputs['files']['terrain']['sha256']),
                path_block=[60,59],terrain_cell=[15,14],additional_blocks=[],
                goals=[dict(spawner_id=p['spawner_id'],X=no_posture_route['Idle'][0],Y=no_posture_route['Idle'][1])])
            root_assignment['spawn_scenes'].append(dict(spawner_id=p['spawner_id'],scene=no_posture_scene))
        if priest_inputs:
            if priest_population_route:runtime['world_threat_facts_limits']['max_owners']=12
            for row in (priest_population_route['qualified'] if priest_population_route else [priest_route]):
                p=row['Spawn']
                root_assignment['capacity']+=1;root_assignment['expected_npc_spawns'].append(p)
                priest_scene=json.loads(json.dumps(hold_scene))
                priest_scene['hold_position']['definition']=dict(path='/hold-priest-definition.json',sha256=priest_inputs['files']['definition']['sha256'])
                priest_scene['static_source']=dict(path='/hold-priest-static.json',sha256=priest_inputs['files']['static']['sha256'])
                priest_scene['static_spec']['SHA256']=priest_inputs['files']['static']['sha256']
                priest_scene['navigation']['goals']=[dict(spawner_id=p['spawner_id'],X=row['Home'][0],Y=row['Home'][1])]
                priest_scene['navigation']['additional_blocks']=[]
                if p['spawner_id']!=4846:
                    block={41199:'059059',41198:'056059',167879:'058058'}[p['spawner_id']]
                    priest_scene['navigation']['additional_blocks']=[dict(path_block=[int(block[:3]),int(block[3:])],
                        netmission=dict(path=f'/hold-priest-nav/{block[:3]}_{block[3:]}/netmission0.bai',sha256=priest_inputs['files']['net_'+block]['sha256']),
                        vertices=dict(path=f'/hold-priest-nav/{block[:3]}_{block[3:]}/vertsmission0.bai',sha256=priest_inputs['files']['vertices_'+block]['sha256']),
                        spawner_ids=[p['spawner_id']])]
                root_assignment['spawn_scenes'].append(dict(spawner_id=p['spawner_id'],scene=priest_scene))
        if armed_hold_inputs:
            second_assignment=next(z for z in runtime['zones'] if z['owner_zone_id']==142)
            assert len(second_assignment['expected_npc_spawns'])==1
            p=armed_hold_route['Spawn']
            second_assignment['capacity']+=1
            second_assignment['expected_npc_spawns'].append(p)
            armed_scene=json.loads(json.dumps(second_assignment['scene']))
            if args.focus_scenario == 'hold-lifecycle' and not crossarm_inputs:
                assert armed_hold_route['OriginalRespawnDelaySeconds']==54
            armed_scene.update(policy='world-hold-no-default-posture10584-lab-v1',basic_skill_id=2,basic_max_range=4,death_respawn=args.focus_scenario=='hold-lifecycle' and not crossarm_inputs,
                hold_position=dict(definition=dict(path='/hold-armed-no-posture-definition.json',sha256=armed_hold_inputs['files']['definition']['sha256']),
                    placements=dict(path='/hold-armed-no-posture-placements.g',sha256=armed_hold_inputs['files']['placements']['sha256'])),
                static_source=dict(path='/hold-armed-no-posture-static.json',sha256=armed_hold_inputs['files']['static']['sha256']),
                static_spec=dict(SHA256=armed_hold_inputs['files']['static']['sha256'],Records=3183,Parts=4227,QueryEntityMask=0x10107,
                    WorldMin=dict(X=14336,Y=13312),WorldMax=dict(X=15360,Y=14336)))
            armed_scene.pop('fresh_static_part137',None);armed_scene.pop('static_mesh_projections',None)
            armed_scene['navigation'].update(netmission=dict(path='/hold-armed-no-posture-net.bai',sha256=armed_hold_inputs['files']['net']['sha256']),
                vertices=dict(path='/hold-armed-no-posture-vertices.bai',sha256=armed_hold_inputs['files']['vertices']['sha256']),
                terrain=dict(path='/hold-armed-no-posture-terrain.dat',sha256=armed_hold_inputs['files']['terrain']['sha256']),
                path_block=[57,53],terrain_cell=[14,13],additional_blocks=[],
                goals=[dict(spawner_id=p['spawner_id'],X=armed_hold_route['Idle'][0],Y=armed_hold_route['Idle'][1])])
            second_assignment.setdefault('spawn_scenes',[]).append(dict(spawner_id=p['spawner_id'],scene=armed_scene))
        if crossarm_inputs:
            assignment=next(z for z in runtime['zones'] if z['owner_zone_id']==142)
            p=crossarm_route['Spawn'];assignment['capacity']+=1;assignment['expected_npc_spawns'].append(p)
            scene=json.loads(json.dumps(armed_scene));scene['policy']='world-damage-hold-position-basic4-lab-v1';scene['death_respawn']=args.focus_scenario=='hold-lifecycle'
            if scene['death_respawn']:assert crossarm_route['OriginalRespawnDelaySeconds']==56
            scene['hold_position']=dict(definition=dict(path='/hold-crossarm-definition.json',sha256=crossarm_inputs['files']['definition']['sha256']),
                placements=dict(path='/hold-crossarm-placements.g',sha256=crossarm_inputs['files']['placements']['sha256']))
            scene['static_source']=dict(path='/hold-crossarm-static.json',sha256=crossarm_inputs['files']['static']['sha256']);scene['static_spec']['SHA256']=scene['static_source']['sha256']
            scene['navigation'].update(netmission=dict(path='/hold-crossarm-net.bai',sha256=crossarm_inputs['files']['net']['sha256']),
                vertices=dict(path='/hold-crossarm-vertices.bai',sha256=crossarm_inputs['files']['vertices']['sha256']),
                terrain=dict(path='/hold-crossarm-terrain.dat',sha256=crossarm_inputs['files']['terrain']['sha256']),
                goals=[dict(spawner_id=p['spawner_id'],X=crossarm_route['Idle'][0],Y=crossarm_route['Idle'][1])])
            if crossarm_population_route:
                row=crossarm_population_route['qualified'][1];extra=row['Spawn']
                assignment['capacity']+=1;assignment['expected_npc_spawns'].append(extra)
                scene['navigation']['goals'].append(dict(spawner_id=extra['spawner_id'],X=row['Home'][0],Y=row['Home'][1]))
                scene['navigation']['additional_blocks']=[dict(path_block=[57,52],
                    netmission=dict(path='/hold-crossarm-net-057052.bai',sha256=crossarm_inputs['files']['net_057052']['sha256']),
                    vertices=dict(path='/hold-crossarm-vertices-057052.bai',sha256=crossarm_inputs['files']['vertices_057052']['sha256']),spawner_ids=[32641])]
                assignment['spawn_scenes'].append(dict(spawner_id=extra['spawner_id'],scene=scene))
            assignment['spawn_scenes'].append(dict(spawner_id=p['spawner_id'],scene=scene))
        if armed_population_route:
            assignment=next(z for z in runtime['zones'] if z['owner_zone_id']==142)
            assert len(assignment['expected_npc_spawns'])==4
            extra_scene=json.loads(json.dumps(armed_scene));extra_scene['death_respawn']=False
            # The same verified source path/spec shares the immutable physical
            # scene with7669; definition/navigation/AI state remain independent.
            extra_scene['static_source']=dict(scene['static_source']);extra_scene['static_spec']=dict(scene['static_spec'])
            rows=armed_population_route['variants'][1]['qualified'][1:]
            extra_scene['navigation']['goals']=[dict(spawner_id=row['Spawn']['spawner_id'],X=row['Home'][0],Y=row['Home'][1]) for row in rows]
            extra_scene['navigation']['additional_blocks']=[dict(path_block=[57,52],
                netmission=dict(path='/hold-crossarm-net-057052.bai',sha256=armed_hold_inputs['files']['net_057052']['sha256']),
                vertices=dict(path='/hold-crossarm-vertices-057052.bai',sha256=armed_hold_inputs['files']['vertices_057052']['sha256']),spawner_ids=[66018])]
            for row in rows:
                p=row['Spawn'];assignment['capacity']+=1;assignment['expected_npc_spawns'].append(p)
                assignment['spawn_scenes'].append(dict(spawner_id=p['spawner_id'],scene=extra_scene))
        if solo_inputs:
            # Same process/catalogs, another original owner and its qualified
            # immutable cell; no replacement of the existing179/142 journeys.
            other = {k:v for k,v in runtime['zones'][1].items() if k not in ('scene','spawn_scenes')}
            other.update(owner_zone_id=solo_inputs['owner_zone_id'],spatial_zone_id=solo_inputs['owner_zone_id'],
                         capacity=2,expected_npc_spawns=[solo_inputs['spawn']])
            other_scene = json.loads(json.dumps(roaming_scene))
            other_scene['death_respawn'] = False
            combat_other = aggressive_solo or solo_inputs['spawn']['template_id'] in (1599,551,7648)
            other_range = 3 if solo_inputs['spawn']['template_id'] in (551,7648) else 4
            other_scene.update(policy='world-near-aggressive-roaming1598-lab-v1' if aggressive_solo else 'world-single-damage-roaming3497-lab-v1' if combat_other else 'world-idle-roaming3497-lab-v1',
                basic_skill_id=2 if combat_other else 0,basic_max_range=other_range if combat_other else 0,
                static_source=dict(path='/solo-static',sha256=solo_inputs['files']['static']['sha256']),
                static_spec=solo_inputs['static_spec'],
                roaming=dict(idle_source=dict(path='/solo-definition',sha256=solo_inputs['files']['definition']['sha256']),lua_seed=args.population_lua_seed if solo_population else 1,cry_seed=1))
            if solo_inputs.get('original_self_area_birth'):
                other_scene['roaming']['self_area'] = dict(placements=dict(path='/solo-placements',sha256=solo_inputs['files']['placements']['sha256']),zone_origin=solo_inputs['zone_origin'])
            navigation = other_scene['navigation']
            navigation.update(netmission=dict(path='/solo-net',sha256=solo_inputs['files']['net']['sha256']),
                vertices=dict(path='/solo-vertices',sha256=solo_inputs['files']['vertices']['sha256']),
                terrain=dict(path='/solo-terrain',sha256=solo_inputs['files']['terrain']['sha256']),
                path_block=solo_inputs['path_block'],terrain_cell=solo_inputs['terrain_cell'],
                goals=[dict(spawner_id=solo_inputs['spawn']['spawner_id'],X=solo_route['Idle'][0],Y=solo_route['Idle'][1])])
            navigation.pop('additional_blocks',None)
            if solo_population:
                extra = solo_population['input']['spawn']
                cohort=solo_inputs['source_cohort'] if solo_population.get('area_cohort') else [solo_inputs['spawn'],extra]
                other['capacity'] = len(cohort)+1
                other['expected_npc_spawns'].extend(cohort[1:])
                home = solo_population['witness']['Idle']
                if solo_population.get('area_cohort'):
                    # Both original slots use this one authenticated source
                    # spawner, area and planner. Each life retains its own anchor.
                    assert extra['spawner_id']==solo_inputs['spawn']['spawner_id']
                elif solo_population.get('ground'):
                    pop=solo_population['input'];extra_scene=json.loads(json.dumps(other_scene))
                    extra_scene['static_source']=dict(path='/solo-population-static',sha256=pop['files']['static']['sha256'])
                    extra_scene['static_spec']=pop['static_spec']
                    extra_scene['navigation'].update(netmission=dict(path='/solo-population-net',sha256=pop['files']['net']['sha256']),
                        vertices=dict(path='/solo-population-vertices',sha256=pop['files']['vertices']['sha256']),
                        terrain=dict(path='/solo-population-terrain',sha256=pop['files']['terrain']['sha256']),
                        path_block=pop['path_block'],terrain_cell=pop['terrain_cell'],goals=[dict(spawner_id=extra['spawner_id'],X=home[0],Y=home[1])])
                    other['spawn_scenes']=[dict(spawner_id=extra['spawner_id'],scene=extra_scene)]
                else:
                    navigation['goals'].append(dict(spawner_id=extra['spawner_id'],X=home[0],Y=home[1]))
            if args.aggressive_roaming_neighbor:
                neighbor = solo_route['MixedNeighbor']; extra = neighbor['Spawn']
                other['capacity'] = 3
                other['expected_npc_spawns'].append(extra)
                neighbor_scene = json.loads(json.dumps(other_scene))
                neighbor_scene['policy'] = 'world-single-damage-roaming3497-lab-v1'
                neighbor_scene['roaming']['idle_source'] = dict(path='/solo-neighbor-definition',sha256=neighbor['DefinitionSHA'])
                origin = solo_inputs['zone_origin']
                neighbor_scene['navigation']['goals'] = [dict(spawner_id=extra['spawner_id'],X=origin[0]+extra['x'],Y=origin[1]+extra['y'])]
                other['spawn_scenes'] = [dict(spawner_id=extra['spawner_id'],scene=neighbor_scene)]
            existing = next((z for z in runtime['zones'] if z['owner_zone_id']==solo_inputs['owner_zone_id']),None)
            if existing is not None:
                ground_spawner = 4905 if solo_inputs.get('original_self_area_birth') else 26613
                assert (solo_inputs['owner_zone_id'],solo_inputs['spawn']['template_id'],solo_inputs['spawn']['spawner_id']) == (179,7648,ground_spawner)
                assert (not solo_population or solo_population.get('ground')) and not args.aggressive_roaming_neighbor
                assert len(existing['expected_npc_spawns'])==2 and not any(p['spawner_id']==ground_spawner for p in existing['expected_npc_spawns'])
                existing['capacity'] += len(other['expected_npc_spawns'])
                existing['expected_npc_spawns'].extend(other['expected_npc_spawns'])
                runtime['world_threat_facts_limits']['max_owners'] = max(
                    runtime['world_threat_facts_limits']['max_owners'], len(existing['expected_npc_spawns']))
                existing.setdefault('spawn_scenes',[]).append(dict(spawner_id=ground_spawner,scene=other_scene))
                existing['spawn_scenes'].extend(other.get('spawn_scenes',[]))
            else:
                other['scene'] = other_scene
                runtime['zones'].append(other)
        if defined_hold:
            def defined_ref(digest):
                assert digest in defined_assets
                return dict(path='/hold-defined-fist3/'+digest,sha256=digest)
            f32 = lambda x: struct.unpack('<f',struct.pack('<f',x))[0]
            for group in defined_certificate['Groups']:
                owner=group.get('OwnerZoneID',179);origin=group.get('ZoneOrigin',[14336,13312])
                assignment=next((z for z in runtime['zones'] if z['owner_zone_id']==owner),None)
                if assignment is None:
                    assignment=dict(owner_zone_id=owner,normal_instance_id=0,actor_instance_id=0,runtime_world_id=0,
                        transform_instance_id=0,spatial_zone_id=owner,world_spawn_route_instance_id=0,capacity=1,expected_npc_spawns=[])
                    runtime['zones'].append(assignment)
                scene = dict(policy='world-hold-defined-fist3-lab-v1',basic_skill_id=2,basic_max_range=3,max_route_distance=100,
                    static_source=defined_ref(group['StaticSpec']['SHA256']),static_spec=group['StaticSpec'],
                    hold_position=dict(definition=defined_ref(defined_certificate['DefinitionSHA']),
                        placements=defined_ref(group.get('PlacementsSHA',defined_certificate.get('PlacementsSHA'))),
                        qualification=defined_ref(defined_hold['files']['qualification']['sha256'])),
                    navigation=dict(netmission=defined_ref(group['NetSHA']),vertices=defined_ref(group['VerticesSHA']),
                        terrain=defined_ref(group['TerrainSHA']),models=defined_ref(group['ModelsSHA']),
                        path_block=group['Block'],terrain_cell=group['Cell'],
                        goals=[dict(spawner_id=s['spawner_id'],X=f32(origin[0]+f32(s['x'])),Y=f32(origin[1]+f32(s['y']))) for s in group['Spawns']]))
                assignment['expected_npc_spawns'].extend(group['Spawns'])
                if 'scene' not in assignment: assignment['scene']=scene
                else: assignment.setdefault('spawn_scenes',[]).extend(dict(spawner_id=s['spawner_id'],scene=scene) for s in group['Spawns'])
                assignment['capacity'] += len(group['Spawns'])
            runtime['world_threat_facts_limits']['max_owners'] = max(32,runtime['world_threat_facts_limits']['max_owners'])
        boot_inputs = run / 'application-inputs'
        boot_inputs.mkdir()
        if solo_inputs:
            mapped = json.loads(json.dumps(solo_inputs))
            for name, record in mapped['files'].items(): record['path'] = '/solo-' + name
            save(boot_inputs/'solo-roaming-inputs.json',mapped)
            guard_mounts += ['--mount',f'type=bind,source={boot_inputs}/solo-roaming-inputs.json,target=/solo-roaming-inputs.json,readonly']
        if solo_population:
            mapped = json.loads(json.dumps(solo_population['input']))
            for name,record in mapped['files'].items(): record['path'] = ('/solo-population-' if solo_population.get('ground') else '/solo-') + name
            save(boot_inputs/'solo-population-inputs.json',mapped)
            guard_mounts += ['--mount',f'type=bind,source={boot_inputs}/solo-population-inputs.json,target=/solo-population-inputs.json,readonly']
        save(boot_inputs / 'runtime.json', runtime)
        world_config = dict(GameContentRoot='/src/AAEmu.Game',
            GameBridge=dict(Enabled=False), ZoneHost=dict(Enabled=False),
            ZoneNetwork=dict(Host='127.0.0.1', Port=28430),
            PublicNetwork=dict(Host='127.0.0.1', Port=28419),
            GoZones=dict(Enabled=True, WorkerExecutable='/zoneworker', WorkerSha256=worker['CLI_ELF_SHA256'],
                RuntimeConfigPath='/out/application-inputs/runtime.json',
                RuntimeConfigSha256=H((boot_inputs / 'runtime.json').read_bytes()),
                NormalListenPort=28410, ActorListenPort=28412, ActorEpoch=68000,
                StartupTimeoutMilliseconds=15000, StopTimeoutMilliseconds=20000,
                CapturePeriodMilliseconds=50, MaxActorsPerPump=(4 if args.multi_guard else 2), CaptureTimeoutMilliseconds=5000))
        game_config = dict(Id=1, SecretKey='zonego-isolated-bootstrap-no-auth', DiscordToken='',
            Account=dict(AccessLevelDefault=(50 if args.npc_death_respawn else 0),
                AccessLevelFirstAccount=(50 if args.npc_death_respawn else 0), AccessLevelFirstCharacter=(50 if args.npc_death_respawn else 0)),
            Network=dict(Host='127.0.0.1', Port=28419, NumConnections=8),
            StreamNetwork=dict(Host='127.0.0.1', Port=28420),
            WebApiNetwork=dict(Host='127.0.0.1', Port=28421),
            LoginNetwork=dict(Host='127.0.0.1', Port=28429),
            Connections=dict(AutoApplyUpdates=True, MySQLProvider=dict(Host='127.0.0.1', Port=3306,
                User='root', Password='', Database='zonego_full', SslMode='Disabled')),
            World=dict(GeoDataMode=False, PreLoadTerrain=False, PreLoadNavmesh=False,
                SpawnDoodads=False, SpawnTransfers=False, SpawnGimmicks=False, SpawnSlaves=False),
            Scripts=dict(LoadStrategy='Reflection'))
        save(boot_inputs / 'world-local.json', world_config)
        save(boot_inputs / 'game-local.json', game_config)
        dungeons = read(REPO / 'AAEmu.Game/Configurations/Dungeons.json')
        dungeons['Dungeons']['AutoCreate'] = []
        save(boot_inputs / 'dungeons.json', dungeons)
        save(boot_inputs / 'client-data.json', dict(ClientData=dict(Sources=['/original/game_pak'])))
        private_inputs[str(compact)] = compact_sha
        private_inputs[str(runtime_source)] = H(runtime_source.read_bytes())
        private_inputs.update({str(p): H(p.read_bytes()) for p in boot_inputs.iterdir()})
        application = dict(actual_entry='AAEmu.World.Program.Main -> AAEmu.Game.Program.Main -> GameService',
            original_full_SQL_and_update_working_hashes=bootstrap_sources,
            compact_read_only=dict(path=str(compact), bytes=compact.stat().st_size, SHA256=compact_sha),
            package_read_only=dict(path=str(pak), bytes=pak_identity[0], mtime_ns=pak_identity[1], whole_file_SHA256_claimed=False),
            isolated_new_database='zonego_full', login_server_or_authentication_claimed=False,
            configured_cohort='Main0 only; original config disables dungeon autocreate and four auxiliary spawn domains',
            source_load_bypasses=False, manual_World_or_manager_fixtures=False)
        application['source137_RAM_inputs'] = static137_inputs
        application['source137_actor_encounter_setup'] = source137_setup_sha # Acceptance requires actual read/block/chase/damage/return below.
        if args.reuse_application_bootstrap_proof:
            prior_path = args.reuse_application_bootstrap_proof.resolve()
            assert prior_path.is_relative_to(OUT) and prior_path.name == 'proof.json'
            prior = read(prior_path)
            prior_run = prior_path.parent
            prior_manifest_path = prior_run / 'source-manifest.json'
            prior_manifest = read(prior_manifest_path)
            reused_application_path = prior_run / 'application-bootstrap/application-bootstrap.json'
            accepted_app = read(reused_application_path)
            assert accepted_app['passed'] and accepted_app['ApplicationStarted'] and accepted_app['ApplicationStopped']
            assert accepted_app['signal_sent'] and accepted_app['WorldMain_exit'] == 0
            assert prior['base'] == BASE and prior['Go_ELF_SHA256'] == worker['CLI_ELF_SHA256']
            for key in ('source_before_after_equal', 'Go_source_before_after_equal', 'foreign58_before_after_equal',
                        'method_before_after_equal', 'csharp_freeze_inputs_before_after_equal', 'private_inputs_before_after_equal'):
                assert prior[key], key
            # The real application branch does not invoke the Scene stimulus.
            # Permit only its local cadence/precheck fix; all application code,
            # entry dispatch, helper, dependencies and Go bytes must still match.
            skipped = 'Tools/AA10GoWorldCaptureScheduleProbe/GuardScene.cs'
            for path, digest in prior['source_hashes'].items():
                if path != skipped:
                    assert H(repo_path(path).read_bytes()) == digest, path
            for field in ('dependency_hashes',):
                for path, digest in prior[field].items():
                    assert H(repo_path(path).read_bytes()) == digest, path
            for path, digest in prior_manifest['declared_dependency_source_hashes'].items():
                assert H(repo_path(path).read_bytes()) == digest, path
            prior_application = prior['application_bootstrap']
            for field in ('original_full_SQL_and_update_working_hashes', 'compact_read_only', 'package_read_only'):
                assert prior_application[field] == application[field], field
            for name in ('runtime.json', 'world-local.json', 'game-local.json', 'dungeons.json', 'client-data.json'):
                assert (boot_inputs / name).read_bytes() == (prior_run / 'application-inputs' / name).read_bytes(), name
            for path in (prior_path, prior_manifest_path, reused_application_path, prior_run / 'application-bootstrap/run.log'):
                private_inputs[str(path)] = H(path.read_bytes())
            application['execution'] = 'reuse successful application component from an overall failed prior run; not reexecuted here'
            application['reused_proof'] = str(prior_path)
            application['reused_result'] = str(reused_application_path)
            application['reused_result_SHA256'] = H(reused_application_path.read_bytes())
            application['unused_scene_source_delta_allowed'] = skipped
            application['prior_overall_run_passed'] = prior['passed']
        else:
            application['execution'] = 'actual application entry executed in this run'
    (run / 'method-run-author.py').write_bytes(Path(__file__).read_bytes())
    (run / 'csharp-freeze-input.json').write_bytes(freeze_bytes)
    (run / 'go-proof-input.json').write_bytes(go_proof_bytes)
    for i, (_, raw) in enumerate(freeze_inputs[1:], 1):
        (run / f'additional-csharp-freeze-{i}.json').write_bytes(raw)
    # Preserve only the small owned Tool sources, not a repository/runtime copy.
    for p in own:
        target = run / ('frontend-regression-sources' if p in frontend_inputs else 'owned-tool-sources') / Path(p).name
        target.parent.mkdir(exist_ok=True)
        target.write_bytes(files[p])
    for p in linked_overlays:
        target = run / 'linked-tool-overlays' / Path(p).name
        target.parent.mkdir(exist_ok=True)
        target.write_bytes(files[p])
    factory_mysql = None
    if uses_factory_mysql:
        sql_name = 'SQL/aaemu_game.sql'
        sql_base = subprocess.check_output(['git', 'show', BASE + ':' + sql_name], cwd=REPO)
        sql_current = repo_path(sql_name).read_bytes()
        assert sql_current.replace(b'\r\n', b'\n') == sql_base.replace(b'\r\n', b'\n')
        tables = ('housings', 'housing_ucc_slots')
        if args.mode == 'guard-main-world':
            tables += ('accounts', 'characters', 'abilities', 'character_collections',
                       'character_active_buffs', 'character_zone_scores', 'items', 'item_containers')
        ddl = []
        for table in tables:
            # A column COMMENT can contain a semicolon (characters does).
            # Keep its complete closing-body line: item_containers has COLLATE
            # there and deliberately no explicit ENGINE in the published DDL.
            pattern = rb'^CREATE TABLE IF NOT EXISTS `' + table.encode() + rb'` \(.*?^\)[^\r\n]*;(?=\r?$)'
            matches = re.findall(pattern, sql_base, re.DOTALL | re.MULTILINE)
            assert len(matches) == 1 and matches[0].count(b'CREATE TABLE') == 1, table
            ddl.append(matches[0])
        seed = b''
        if args.mode == 'guard-main-world':
            # This is game.accounts, not a login/authentication account. The
            # old UTC sentinel distinguishes the real UpdateLoginTime write.
            seed = (b"SET SESSION time_zone = '+00:00';\n"
                    b"INSERT INTO accounts (account_id, last_login) VALUES (2130706433, '2000-01-01 00:00:00');\n")
            if args.multi_guard or args.repeat_guard:
                seed += b"INSERT INTO accounts (account_id, last_login) VALUES (2130706434, '2000-01-01 00:00:00');\n"
        schema = (b'CREATE DATABASE zonego_factory;\nUSE zonego_factory;\n' + b'\n'.join(ddl) +
            b'\n' + seed + b"SET GLOBAL log_output='TABLE';\nSET GLOBAL general_log='ON';\n")
        assert len(schema) < (16384 if args.mode == 'guard-main-world' else 8192) and b'CREATE USER' not in schema
        assert schema.count(b'INSERT INTO ') == ((2 if args.multi_guard or args.repeat_guard else 1) if args.mode == 'guard-main-world' else 0)
        schema_path = run / ('main-world-fixture-schema.sql' if args.mode == 'guard-main-world' else 'factory-empty-schema.sql')
        schema_path.write_bytes(schema)
        private_inputs[str(repo_path(sql_name))] = H(sql_current)
        private_inputs[str(schema_path)] = H(schema)
        factory_mysql = dict(image='mysql@sha256:a532724022429812ec797c285c1b540a644c15e248579c6bfdf12a8fbaab4964',
            source=sql_name, published_source_sha256=H(sql_base), schema_sha256=H(schema), tables=list(tables),
            seeded_rows=((2 if args.multi_guard or args.repeat_guard else 1) if args.mode == 'guard-main-world' else 0), data_in_tmpfs=True, network='none; SDK shares only this namespace via container:id',
            exposed_host_ports=[], accessed_existing_services=False)
        if args.mode == 'guard-main-world':
            factory_mysql.update(cohort='main0_original_logout_save_game_account_fixture',
                seeded_rows_by_table={table: ((2 if args.multi_guard or args.repeat_guard else 1) if table == 'accounts' else 0) for table in tables},
                published_table_DDL_sha256={table: H(statement) for table, statement in zip(tables, ddl)},
                seed_sql_sha256=H(seed), seed_session_time_zone='+00:00',
                game_account_seed=dict(account_id=2130706433, account_id_hex='0x7f000001',
                    last_login_utc='2000-01-01T00:00:00Z', access_level_default=0,
                    login_auth_account_created=False, real_credentials_used=False),
                multi_guard_fixture_account_ids=([2130706433, 2130706434] if args.multi_guard else None),
                repeat_guard_fixture_account_ids=([2130706433, 2130706434] if args.repeat_guard else None),
                character_rows_seeded=0, character_save_expected_after_delete=True,
                original_update_login_time_uses_UTC=True)
    manifest = dict(base=BASE, source_hashes={p: H(b) for p, b in sorted(files.items())},
        own_overlays=own, dependency_overlays=overlays, Go_source_hashes=go_sources,
        Go_proof_sha256=H(go_proof_bytes), Go_ELF_SHA256=H(binary.read_bytes()),
        csharp_freeze_sha256=H(freeze_bytes), context_bytes=len(context), context_sha256=H(context),
        linked_source_hashes=linked_compiled, linked_base_hashes=linked_base_hashes,
        explicit_linked_overlay_hashes=linked_overlays,
        linked_working_source_hashes={p: frozen[p] for p in LINKS},
        SDK=SDK, source_obj_assemblies_RAM_only=True, foreign_current_sha256=foreign_before,
        test_environment={'AAEMU_ZONE_OBJID_HOLD_MS': '0'},
        default_object_id_hold_60000ms_acceptance=False,
        compiled_foreign_handler_base_sha256=handler_base_sha,
        foreign_handler_current_sha256=H(repo_path(FOREIGN_HANDLER).read_bytes()))
    manifest['Go_source_authority'] = ('published_BASE_blobs_and_exact_current_working_inputs' if args.mode in ('guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world') else ('published_git_snapshot' if args.go_published_snapshot else 'current_working_inputs'))
    manifest['Go_proof_source_base_commit'] = worker['source_base_commit']
    manifest['Go_current_differing_inputs_before'] = go_current_differences_before
    manifest['declared_dependency_source_hashes'] = declared_dependencies
    manifest['declared_dependency_compiled_hashes'] = dependency_compiled
    manifest['declared_dependency_EOL_only_differences'] = dependency_eol_only
    manifest['private_input_sha256'] = private_inputs
    manifest['scene_transcript_budgets'] = {'frames_per_channel': 16384, 'bytes_per_channel': 4 * 1024 * 1024, 'worker_events': 32768 if args.reactive_roaming3497 else 16384, 'worker_bytes': (64 if args.focus_scenario == 'hold-lifecycle' or crossarm_inputs else 32 if args.reactive_roaming3497 else 16) * 1024 * 1024} if args.mode in ('guard-scene', 'guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world') else None
    manifest['reactive3497_return_only'] = args.reactive_roaming3497_return_only
    manifest['mode_group'] = args.mode if args.mode in ('player-scene', 'guard-setup', 'guard-scene', 'guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world') else ('supplement' if args.supplement else 'producer')
    manifest['additional_csharp_freeze_sha256'] = {str(p): H(b) for p, b in freeze_inputs[1:]}
    manifest['catalog_input_sha256'] = catalog_expected
    manifest['movement_catalog_consumed_by_setup'] = args.mode in ('guard-scene', 'guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world') # Only the explicit H6 journey consumes the shared planner inputs.
    manifest['World_mutation_exclusion'] = ('cold_construction_exact_World_gate_shared_by_Decode_region_tick_and_Go_dispatch_no_hotattach_or_global_writer_claim' if args.mode in ('guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world') else None)
    manifest['lifecycle_control_cases'] = ['guard-world-revoke', 'guard-world-quarantine'] if args.mode == 'guard-world-teardown' else None
    manifest['factory_mysql'] = factory_mysql
    manifest['factory_control_cases'] = ['guard-world-factory-gated', 'guard-world-factory-legacy'] if args.mode == 'guard-world-factory' else None
    if args.mode == 'guard-world-factory':
        manifest['movement_catalog_consumed_by_setup'] = False
        manifest['scene_transcript_budgets'] = None
    if args.mode == 'guard-main-world':
        if not args.go_published_snapshot:
            manifest['Go_source_authority'] = ('current_frozen_proof_explicit_overlays_and_exact_current_inputs_from_same_BASE' if args.go_current_frozen_source else 'fresh_exact_current_Go_inputs_from_same_BASE')
        manifest['Go_current_frozen_source_requested'] = args.go_current_frozen_source
        manifest['Go_frozen_proof_own_overlays'] = worker['own_overlays'] if args.go_current_frozen_source else None
        manifest['multi_guard'] = args.multi_guard
        manifest['repeat_guard'] = args.repeat_guard
        manifest['npc_death_respawn'] = args.npc_death_respawn
        manifest['npc_corpse_stop'] = args.npc_corpse_stop
        manifest['npc_forced_retire_death'] = args.npc_forced_retire_death
        manifest['npc_live_retire_auto'] = args.npc_live_retire_auto
        manifest['continuous_combat'] = args.continuous_combat
        manifest['explicit_fixture_GM_access'] = 50 if args.npc_death_respawn else 0
        manifest['World_mutation_exclusion'] = 'Actual cold factory MainWorld0 shared by CS Decode, original region tick and Go dispatch; one real World/owner, no new crossWorld claim.'
        manifest['actual_factory_Main0_scene'] = True
        manifest['planned_World_count'] = 1
        manifest['planned_owner_count'] = len(runtime['zones']) if args.application_bootstrap else 3 if solo_inputs else 2 if args.two_zones else 1
        manifest['planned_second_scene_enabled'] = second_motion is not None
        manifest['planned_backend_composition'] = 'GoZoneBackendHost owns process, private listeners, registry, player factory and periodic capture; Program/GameService compile only'
    manifest['selected_mode'] = args.mode
    manifest['application_bootstrap'] = application
    manifest['application_bootstrap_only'] = args.application_bootstrap_only
    manifest['level_read_control'] = args.level_read_control
    manifest['frontend_regression_executed'] = args.mode == 'guard-main-world' and (not args.application_bootstrap_only or args.level_read_control)
    manifest['frontend_regression_source_hashes'] = {p: frozen[p] for p in frontend_inputs}
    manifest['method_source_path'] = str(Path(__file__).resolve())
    manifest['preflight_only'] = args.preflight_only
    manifest['requested_character_level'] = args.character_level
    if args.preflight_only:
        manifest.update(actual_factory_Main0_scene=False, planned_World_count=0,
            planned_owner_count=0, simulated_actors=0, gameplay_executed=False,
            World_mutation_exclusion=None, scene_transcript_budgets=None)
    save(run / 'source-manifest.json', manifest)
    shell = '''set -eu
tar -xf - -C /src
cd /src
dotnet --version
date +%s > /out/build-start-seconds.txt
dotnet build Tools/AA10GoWorldCaptureScheduleProbe/AA10GoWorldCaptureScheduleProbe.csproj -c Release -o /tmp/probe --configfile Tools/AA10GoWorldCaptureScheduleProbe/NuGet.Config -p:UseSharedCompilation=false -p:NuGetAudit=false -p:RestoreSources=/nuget -maxcpucount:2 --disable-build-servers
date +%s > /out/build-end-seconds.txt
sha256sum /tmp/probe/AAEmu.Game.dll /tmp/probe/AAEmu.World.dll /tmp/probe/AA10GoWorldCaptureScheduleProbe.dll
for mode in healthy clock-phase slow-dispatch timeout peer-loss; do
  mkdir -p "/out/$mode"
  dotnet /tmp/probe/AA10GoWorldCaptureScheduleProbe.dll /zoneworker "/out/$mode" "$mode"
done
'''
    if args.supplement:
        modes = args.mode or 'stop-drain eligibility'
        shell = shell[:shell.index('for mode in healthy')] + '''for mode in MODE_LIST; do
  mkdir -p "/out/$mode"
  dotnet /tmp/probe/AA10GoWorldCaptureScheduleProbe.dll /zoneworker "/out/$mode" "$mode" /eligibility-slice.json
done
'''
        shell = shell.replace('MODE_LIST', modes)
    if args.mode == 'player-scene':
        shell = shell.replace('for mode in healthy clock-phase slow-dispatch timeout peer-loss;', 'for mode in player-scene;')
    if args.mode in ('guard-setup', 'guard-scene', 'guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world'):
        shell = shell[:shell.index('for mode in healthy')] + f'test ! -e /src/Data\nln -s /src/AAEmu.Game/Data /src/Data\nmkdir -p /out/{args.mode}\ndotnet /tmp/probe/AA10GoWorldCaptureScheduleProbe.dll /zoneworker /out/{args.mode} {args.mode} /guard-content /guard-assets /guard-route.json\n'
    if args.mode == 'guard-world-teardown':
        shell = shell[:shell.index('mkdir -p /out/guard-world-teardown')] + '''for mode in guard-world-revoke guard-world-quarantine; do
  mkdir -p "/out/$mode"
  dotnet /tmp/probe/AA10GoWorldCaptureScheduleProbe.dll /zoneworker "/out/$mode" "$mode" /guard-content /guard-assets /guard-route.json
done
'''
    if args.mode == 'guard-world-factory':
        shell = shell[:shell.index('mkdir -p /out/guard-world-factory')] + '''for mode in guard-world-factory-gated guard-world-factory-legacy; do
  mkdir -p "/out/$mode"
  dotnet /tmp/probe/AA10GoWorldCaptureScheduleProbe.dll /zoneworker "/out/$mode" "$mode" /guard-content /guard-assets /guard-route.json
done
'''
    if args.mode == 'guard-main-world' and (not args.application_bootstrap_only or args.level_read_control):
        frontend = '''dotnet build Tools/AA10GoPrivateFrontendProbe/AA10GoPrivateFrontendProbe.csproj -c Release -o /tmp/probe --configfile Tools/AA10GoPrivateFrontendProbe/NuGet.Config -p:UseSharedCompilation=false -p:NuGetAudit=false -p:RestoreSources=/nuget -maxcpucount:2 --disable-build-servers
dotnet /tmp/probe/AA10GoPrivateFrontendProbe.dll /src/AAEmu.ZoneGo/internal/wire/testdata/player-fixtures.json > /out/frontend-regression.log 2>&1
cat /out/frontend-regression.log
'''
        shell = shell.replace('test ! -e /src/Data\n', frontend + 'test ! -e /src/Data\n', 1)
    if args.application_bootstrap and not reused_application_path:
        bootstrap_shell = '''ln -sf /original/compact.sqlite3 /src/AAEmu.Game/Data/compact.sqlite3
cp /out/application-inputs/world-local.json /tmp/probe/Config.Local.json
cp /out/application-inputs/game-local.json /src/AAEmu.Game/Config.Local.json
cp /out/application-inputs/dungeons.json /src/AAEmu.Game/Configurations/Dungeons.json
cp /out/application-inputs/client-data.json /src/AAEmu.Game/Configurations/ClientData.json
mkdir -p /out/application-bootstrap
AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 dotnet /tmp/probe/AA10GoWorldCaptureScheduleProbe.dll /zoneworker /out/application-bootstrap guard-main-world /guard-content /guard-assets /guard-route.json > /out/application-bootstrap/run.log 2>&1
cat /out/application-bootstrap/run.log
'''
        if args.continuous_combat:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 dotnet',
                'AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 AAEMU_ZONEGO_CONTINUOUS_COMBAT=1 dotnet')
        if args.skill_families:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 dotnet',
                'AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 AAEMU_ZONEGO_SKILL_FAMILIES=1 dotnet')
        if args.repeat_guard:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 dotnet',
                'AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 AAEMU_ZONEGO_REPEAT_GUARD=1 dotnet')
        if args.npc_death_respawn:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_REPEAT_GUARD=1 dotnet',
                'AAEMU_ZONEGO_REPEAT_GUARD=1 AAEMU_ZONEGO_NPC_DEATH_RESPAWN=1 dotnet')
        if args.npc_live_retire_auto:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_NPC_DEATH_RESPAWN=1 dotnet',
                'AAEMU_ZONEGO_NPC_DEATH_RESPAWN=1 AAEMU_ZONEGO_NPC_LIVE_RETIRE_AUTO=1 dotnet')
        if args.npc_forced_retire_death:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_NPC_DEATH_RESPAWN=1 dotnet',
                'AAEMU_ZONEGO_NPC_DEATH_RESPAWN=1 AAEMU_ZONEGO_NPC_FORCED_RETIRE_DEATH=1 dotnet')
        if args.npc_corpse_stop:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_NPC_DEATH_RESPAWN=1 dotnet',
                'AAEMU_ZONEGO_NPC_DEATH_RESPAWN=1 AAEMU_ZONEGO_NPC_CORPSE_STOP=1 dotnet')
        if args.two_zones:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 dotnet',
                'AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 AAEMU_ZONEGO_TWO_ZONES=1 dotnet')
            if second_motion is not None:
                bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_TWO_ZONES=1 dotnet',
                    'AAEMU_ZONEGO_TWO_ZONES=1 AAEMU_ZONEGO_SECOND_SCENE=1 dotnet')
        if args.multi_guard:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 dotnet',
                'AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 AAEMU_ZONEGO_MULTI_GUARD=1 '
                f'AAEMU_ZONEGO_SECOND_ROUTE_SHA256={args.second_route_sha256} '
                'AAEMU_ZONEGO_SECOND_STATIC_SHA256=ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b dotnet')
        if roaming3497 is not None:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 ',
                'AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 AAEMU_ZONEGO_ROAMING3497=1 ' +
                ('AAEMU_ZONEGO_REACTIVE_ROAMING3497=1 ' if args.reactive_roaming3497 else '') +
                ('AAEMU_ZONEGO_ROAMING_DEATH_RESPAWN=1 ' if args.roaming_death_respawn else '') +
                ('AAEMU_ZONEGO_REACTIVE_ROAMING3497_RETURN_ONLY=1 ' if args.reactive_roaming3497_return_only else ''))
        if args.level_read_control:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 ', 'AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 AAEMU_ZONEGO_LEVEL_READ_CONTROL=1 ')
        if solo_inputs:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 ', 'AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 AAEMU_ZONEGO_OTHER_SOLO_ROAMING=1 ')
        if solo_population:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 ', 'AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 AAEMU_ZONEGO_SOLO_POPULATION=1 ')
        if args.focus_scenario:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 ',
                'AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 AAEMU_ZONEGO_FOCUS_SCENARIO=' + args.focus_scenario + ' ')
        if args.character_level is not None:
            bootstrap_shell = bootstrap_shell.replace('AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 ',
                'AAEMU_ZONEGO_APPLICATION_BOOTSTRAP_PROBE=1 AAEMU_ZONEGO_CHARACTER_LEVEL=' + str(args.character_level) + ' ')
        if args.preflight_only:
            environment = ('AAEMU_ZONEGO_FOCUS_SCENARIO=' + args.focus_scenario + ' ') if args.focus_scenario else ''
            if args.character_level is not None:
                environment += 'AAEMU_ZONEGO_CHARACTER_LEVEL=' + str(args.character_level) + ' '
            if solo_inputs:
                environment += 'AAEMU_ZONEGO_OTHER_SOLO_ROAMING=1 '
            if solo_population:
                environment += 'AAEMU_ZONEGO_SOLO_POPULATION=1 '
            bootstrap_shell = ('mkdir -p /out/preflight\n' + environment +
                'dotnet /tmp/probe/AA10GoWorldCaptureScheduleProbe.dll /zoneworker /out/preflight preflight > /out/preflight/run.log 2>&1\n'
                'cat /out/preflight/run.log\n')
        if args.preflight_hosted_replay:
            bootstrap_shell+='AAEMU_ZONEGO_REACTIVE_ROAMING3497=1 dotnet /tmp/probe/AA10GoWorldCaptureScheduleProbe.dll /zoneworker /out/preflight hosted-transcript-replay /preflight-hosted-transcript.jsonl\n'
        if args.application_bootstrap_only:
            shell = shell[:shell.index('test ! -e /src/Data\n')] + bootstrap_shell
        else:
            shell = shell.replace('test ! -e /src/Data\n', bootstrap_shell + 'test ! -e /src/Data\n', 1)
    (run / 'run.sh').write_text(shell, encoding='utf-8', newline='\n')
    command = ['docker', 'run', '--rm', '-i', '--pull', 'never', '--network', 'none', '--read-only',
        '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges', '--cpus', '2', '--memory', '3g', '--pids-limit', '256', '--ulimit', 'core=0',
        '--tmpfs', '/src:rw,exec,nosuid,size=256m', '--tmpfs', '/tmp:rw,exec,nosuid,size=768m',
        '--mount', f'type=bind,source={ROOT}/artifacts/cache/nuget,target=/nuget,readonly',
        '--mount', f'type=bind,source={run},target=/out',
        '--mount', f'type=bind,source={binary},target=/zoneworker,readonly',
        '--mount', f'type=bind,source={catalog_path},target=/catalog.zgpack,readonly',
        '-e', 'NUGET_PACKAGES=/nuget', '-e', 'DOTNET_CLI_HOME=/tmp/cli', '-e', 'DOTNET_PROCESSOR_COUNT=2',
        '-e', 'AAEMU_ZONE_OBJID_HOLD_MS=0', SDK, 'sh', '-c', shell]
    if args.go_runtime_diagnostics:
        command[command.index('-e'):command.index('-e')] = ['-e', 'AAEMU_ZONEGO_PROFILE_DIR=/out/go-runtime-profile']
    if args.supplement:
        command[command.index('-e'):command.index('-e')] = ['--mount', f'type=bind,source={args.eligibility_slice.resolve()},target=/eligibility-slice.json,readonly']
    if guard_mounts:
        command[command.index('-e'):command.index('-e')] = guard_mounts
    if args.application_bootstrap and not reused_application_path:
        command[command.index('-e'):command.index('-e')] = [
            '--mount', f'type=bind,source={compact},target=/original/compact.sqlite3,readonly',
            '--mount', f'type=bind,source={pak},target=/original/game_pak,readonly']
    tick = time.monotonic()
    mysql_id = None
    db_name = 'zonego-factory-mysql-' + run.name.removeprefix('run-').lower()
    sdk_name = 'zonego-factory-sdk-' + run.name.removeprefix('run-').lower()
    metrics = None
    metrics_summary = None
    preflight_cleanup = None
    try:
        if factory_mysql is not None or args.preflight_only:
            command[2:2] = ['--name', sdk_name, '--label', 'aaemu.zonego.factory-run=' + run.name]
        if factory_mysql is not None:
            db_command = ['docker', 'run', '--detach', '--pull', 'never', '--name', db_name,
                '--label', 'aaemu.zonego.factory-run=' + run.name,
                '--network', 'none', '--read-only', '--user', '999:999', '--cap-drop', 'ALL',
                '--security-opt', 'no-new-privileges', '--cpus', '1', '--memory', '512m', '--pids-limit', '128',
                '--tmpfs', '/var/lib/mysql:rw,nosuid,size=512m,uid=999,gid=999',
                '--tmpfs', '/var/run/mysqld:rw,nosuid,size=8m,uid=999,gid=999',
                '--tmpfs', '/tmp:rw,nosuid,size=32m,uid=999,gid=999',
                '--mount', f'type=bind,source={schema_path},target=/docker-entrypoint-initdb.d/10-world-factory.sql,readonly',
                '-e', 'MYSQL_ALLOW_EMPTY_PASSWORD=yes', factory_mysql['image'],
                '--bind-address=127.0.0.1', '--skip-log-bin', '--performance-schema=OFF',
                '--innodb-buffer-pool-size=64M', '--innodb-redo-log-capacity=32M']
            (run / 'factory-mysql-command.json').write_text(json.dumps(db_command, indent=2) + '\n', encoding='utf-8')
            mysql_id = subprocess.check_output(db_command, timeout=20).decode().strip()
            assert re.fullmatch('[0-9a-f]{64}', mysql_id)
            factory_mysql['container_id'] = mysql_id
            ready_until = time.monotonic() + 60
            while True:
                remaining = ready_until - time.monotonic()
                if remaining <= 0:
                    raise RuntimeError('isolated factory MySQL readiness deadline expired; see retained log')
                try:
                    ready = subprocess.run(['docker', 'exec', mysql_id, 'mysql', '--protocol=tcp', '-h127.0.0.1',
                        '-uroot', '--batch', '--skip-column-names', '-e', 'SELECT COUNT(*) FROM zonego_factory.housings'],
                        capture_output=True, timeout=min(3, remaining))
                except subprocess.TimeoutExpired:
                    continue
                if ready.returncode == 0 and ready.stdout.strip() == b'0':
                    break
                remaining = ready_until - time.monotonic()
                if remaining <= 0:
                    continue
                alive = subprocess.run(['docker', 'inspect', '--format', '{{.State.Running}}', mysql_id],
                    capture_output=True, timeout=min(3, remaining))
                if alive.returncode != 0 or alive.stdout.strip() != b'true':
                    raise RuntimeError('isolated factory MySQL stopped before readiness; see retained log')
                time.sleep(min(.5, max(0, ready_until - time.monotonic())))
            # Init SQL runs in the image's temporary socket-only server.
            # Configure and verify the final TCP server, whose globals start fresh.
            log_settings = subprocess.run(['docker', 'exec', mysql_id, 'mysql', '--protocol=tcp', '-h127.0.0.1',
                '-uroot', '--batch', '--skip-column-names', '-e',
                "SET GLOBAL log_output='TABLE'; SET GLOBAL general_log='ON'; SELECT @@GLOBAL.general_log, @@GLOBAL.log_output;"],
                capture_output=True, timeout=5)
            (run / 'factory-mysql-log-settings.tsv').write_bytes(log_settings.stdout + log_settings.stderr)
            if log_settings.returncode != 0 or log_settings.stdout.strip() != b'1\tTABLE':
                raise RuntimeError('final isolated MySQL server logging was not enabled and verified')
            factory_mysql['final_TCP_server_general_log_verified'] = True
            command[command.index('--network') + 1] = 'container:' + mysql_id
        if args.application_bootstrap and not reused_application_path and not args.preflight_only:
            assert factory_mysql is not None
            metrics = OwnedRuntimeMetrics(run, sdk_name, db_name)
            metrics.start()
        with (run / 'run.log').open('wb') as log:
            result = subprocess.run(command, input=context, stdout=log, stderr=subprocess.STDOUT, timeout=180 if args.preflight_only else (900 if args.npc_death_respawn or args.roaming_death_respawn or args.focus_scenario == 'hold-lifecycle' else 540) if args.application_bootstrap else 360)
    except BaseException as error:
        if factory_mysql is not None:
            factory_mysql['setup_or_execution_error'] = repr(error)
        raise
    finally:
        if metrics is not None:
            try:
                metrics_summary = metrics.close()
            except Exception as error:
                # Metric retention must never bypass owned container cleanup.
                metrics_summary = dict(collector_joined=not metrics.thread.is_alive(),
                    measurement_accepted=False, errors=[dict(error=repr(error))])
        if factory_mysql is not None or args.preflight_only:
            cleanup_errors = []
            def remove_own_container(name, log_name=None):
                # A successful empty listing proves absence. Docker/daemon errors
                # are not interpreted as NotFound, and name collisions are never
                # removed unless the exact per-run ownership label matches.
                try:
                    def present():
                        probe = subprocess.run(['docker', 'container', 'ls', '--all', '--quiet',
                            '--filter', 'name=^/' + name + '$'], capture_output=True, timeout=5)
                        if probe.returncode != 0:
                            raise RuntimeError('cannot verify container absence: ' + probe.stderr.decode(errors='replace'))
                        return bool(probe.stdout.strip())
                    if not present():
                        return True
                    owner = subprocess.run(['docker', 'inspect', '--format',
                        '{{ index .Config.Labels "aaemu.zonego.factory-run" }}', name], capture_output=True, timeout=5)
                    if owner.returncode != 0 or owner.stdout.decode().strip() != run.name:
                        raise RuntimeError('container ownership could not be verified: ' + name)
                    if log_name is not None:
                        try:
                            db_log = subprocess.run(['docker', 'logs', '--tail', '200', name], capture_output=True, timeout=5)
                            if db_log.returncode != 0:
                                raise RuntimeError('owned container log read failed')
                            (run / log_name).write_bytes(db_log.stdout + db_log.stderr)
                            # Keep raw SQL server evidence even when the Tool's
                            # higher-level witness fails. HEX preserves exact
                            # statement bytes; only this empty isolated DB exists.
                            sql_log = subprocess.run(['docker', 'exec', name, 'mysql', '--protocol=tcp', '-h127.0.0.1',
                                '-uroot', '--batch', '--raw', '-e',
                                'SELECT event_time, thread_id, command_type, HEX(argument) FROM mysql.general_log '
                                + ('ORDER BY event_time DESC, thread_id DESC LIMIT 1024' if args.application_bootstrap
                                   else 'ORDER BY event_time, thread_id LIMIT 1024')], capture_output=True, timeout=5)
                            if sql_log.returncode != 0:
                                raise RuntimeError('isolated SQL server log export failed: ' + sql_log.stderr.decode(errors='replace'))
                            sql_bytes = sql_log.stdout
                            if args.application_bootstrap:
                                # Preserve the scene's latest bounded SQL witness,
                                # rather than losing it behind all bootstrap loads.
                                rows = sql_bytes.splitlines(keepends=True)
                                sql_bytes = rows[0] + b''.join(reversed(rows[1:]))
                            (run / 'factory-mysql-general-log.tsv').write_bytes(sql_bytes)
                        except Exception as error:
                            cleanup_errors.append(dict(container=name, phase='retain-log', error=repr(error)))
                    removal = subprocess.run(['docker', 'rm', '--force', name], capture_output=True, timeout=10)
                    if removal.returncode != 0:
                        raise RuntimeError('owned container removal failed: ' + removal.stderr.decode(errors='replace'))
                    return not present()
                except Exception as error:
                    cleanup_errors.append(dict(container=name, error=repr(error)))
                    return False
            # The SDK shares this namespace, so remove it before its sidecar.
            sdk_removed = remove_own_container(sdk_name)
            if factory_mysql is not None:
                factory_mysql['SDK_removed_after_run'] = sdk_removed
                factory_mysql['removed_after_run'] = remove_own_container(db_name, 'factory-mysql.log')
                factory_mysql['cleanup_errors'] = cleanup_errors
                save(run / 'factory-mysql-result.json', factory_mysql)
            else:
                preflight_cleanup = dict(SDK_removed_after_run=sdk_removed, cleanup_errors=cleanup_errors)
                save(run / 'preflight-cleanup.json', preflight_cleanup)
    private_stable = all(H(Path(p).read_bytes()) == s for p, s in private_inputs.items())
    method_stable = H(Path(__file__).read_bytes()) == method_before
    application_inputs_stable = (not args.application_bootstrap or
        (pak.stat().st_size, pak.stat().st_mtime_ns) == pak_identity)
    freeze_stable = all(path.read_bytes() == raw for path, raw in freeze_inputs)
    source_stable = all(H(repo_path(p).read_bytes()) == s for p, s in frozen.items())
    go_stable = (verify_go_snapshot() and H(binary.read_bytes()) == worker['CLI_ELF_SHA256'] and
                 go_proof.read_bytes() == go_proof_bytes)
    go_current_differences_after = [p for p, s in go_sources.items() if H(repo_path(p).read_bytes()) != s]
    if args.mode in ('guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world'):
        go_stable = go_stable and not go_current_differences_after
    foreign_stable = all(H(repo_path(p).read_bytes()) == s for p, s in foreign_before.items())
    same_tool_set = own == sorted([*(p.relative_to(REPO).as_posix() for p in tool_directory.iterdir()
        if p.is_file() and p.suffix.lower() in ('.cs', '.csproj', '.config')), *frontend_inputs])
    proof = dict(passed=result.returncode == 0 and source_stable and go_stable and foreign_stable and same_tool_set and private_stable and method_stable and freeze_stable and application_inputs_stable,
        exit_code=result.returncode, seconds=time.monotonic() - tick, run_relative=run.name, base=BASE,
        source_hashes={p: frozen[p] for p in own}, dependency_hashes=overlays, explicit_linked_overlay_hashes=linked_overlays,
        source_before_after_equal=source_stable and same_tool_set, Go_source_before_after_equal=go_stable,
        foreign58_before_after_equal=foreign_stable, Go_ELF_SHA256=H(binary.read_bytes()),
        Go_proof_sha256=H(go_proof_bytes), source_manifest_sha256=H((run / 'source-manifest.json').read_bytes()),
        csharp_freeze_inputs_before_after_equal=freeze_stable, additional_csharp_freeze_sha256=manifest['additional_csharp_freeze_sha256'], catalog_input_sha256=catalog_expected,
        method_sha256=method_before, method_before_after_equal=method_stable, method_source_path=str(Path(__file__).resolve()),
        mode_group=args.mode if args.mode in ('player-scene', 'guard-setup', 'guard-scene', 'guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world') else ('supplement' if args.supplement else 'producer'),
        Go_source_authority=manifest['Go_source_authority'], Go_current_working_tree_asserted_equal=(not args.go_published_snapshot or args.mode in ('guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world')),
        Go_current_differing_inputs_before=go_current_differences_before, Go_current_differing_inputs_after=go_current_differences_after, selected_mode=args.mode, private_input_sha256=private_inputs, private_inputs_before_after_equal=private_stable, Go_rebuilt=False,
        test_environment={'AAEMU_ZONE_OBJID_HOLD_MS': '0'}, default_object_id_hold_60000ms_acceptance=False,
        player_input_scope=('Original GameProtocolHandler.OnReceive(ISession), original plaintext level1 framing/fragmentation and temporary exact GameConnectionTable lookup, then original CSMoveUnitPacket.Decode. Fixture-provisioned Character; no Game socket/authentication/logout acceptance.' if args.mode == 'guard-main-world' else ('Original CSMoveUnitPacket.Decode, Player XY movement, H4 and autonomous NPC replan. Dispatcher/gate and concurrent-writer acceptance is mode-specific; no socket/login/velocity/fullLife guard acceptance.' if args.mode in ('guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory') else None)),
        World_mutation_exclusion=manifest['World_mutation_exclusion'],
        lifecycle_control_cases=manifest['lifecycle_control_cases'],
        lifecycle_scope=('Controlled revoke/dispose and one pre-cleanup dispatch failure with real Repair API; reused positive72 scene; no new general writer/handoff/startup/RAM acceptance.' if args.mode == 'guard-world-teardown' else None),
        routing_scope=('Real PlayerEnterService routing APIs and registry alias/population fences, simulated Loaded Native0/9 sinks only; Program not executed and native TCP/gameplay not proven.' if args.mode in ('guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world') else None),
        scope=('Integrated original NPC8172/visible Character/World179 through one H6 owner: Go autonomous target/chase, original World basic skill, counterpart replica retirement and return; configured static source only, no native flag/global physics/login/functional RAM parity.' if args.mode in ('guard-scene', 'guard-routing', 'guard-player-move', 'guard-world-mutations', 'guard-world-teardown', 'guard-world-factory', 'guard-main-world') else ('Original NPC8172/World179 provision, equipment/passive/getters and Player presence in same H5 owner; side-effect-free original heading primitives only; no movement/AI/attack/clearance.' if args.mode == 'guard-setup' else ('Player prerequisite: original Character admission, observations and ReplicaOnly lifecycle in the same existing H5 owner as a factory NPC; no detection/chase/attack/navigation claim.' if args.mode == 'player-scene' else (('Eligibility-only: eight direct World owner policy calls, real H4 baselines; no H5 request TCP/Go planner or navigation clearance.' if args.mode == 'eligibility' else 'Supplement: Stop+Drain without Dispose and eight direct World eligibility API calls, real H4 baselines but no H5 request TCP/Go planner or navigation clearance.') if args.supplement else 'Producer-only periodic capture through real TCP/World, DATA129 copies7/8; no autonomous movement.')))))
    if args.mode == 'guard-world-teardown':
        proof['scope'] = 'Lifecycle controls only on original NPC/Character/gated World before Basic: revoke/dispose while an original Go action is held, then exact cleanup or injected dispatch fault/quarantine/real Repair. Positive scene72 is reused, not rerun or newly claimed.'
        proof['player_input_scope'] = 'Original CS Decode contender from a separate thread; partial input for retained-writer lifecycle control only, not the complete Player journey.'
        proof['routing_scope'] = 'Existing registry fences during controlled revoke/quarantine/repair/disposal. Positive native-sink routing proof72 is reused, not newly executed by these lifecycle cases.'
    if args.mode == 'guard-world-factory':
        proof['factory_control_cases'] = manifest['factory_control_cases']
        proof['factory_mysql'] = factory_mysql
        proof['passed'] = (proof['passed'] and factory_mysql['removed_after_run'] and
            factory_mysql['SDK_removed_after_run'] and not factory_mysql['cleanup_errors'])
        proof['scope'] = 'Actual public World factory cold Main0 from original main_world XML, selection/reuse/defaults and complete original factory initialization over empty isolated persistence; no Main/Program/services/player/Go ingress acceptance.'
        proof['player_input_scope'] = None
        proof['routing_scope'] = None
        proof['World_mutation_exclusion'] = 'Construction-time gate selection at actual factory; known writer exclusion/lifecycle positive72/73 reused, not rerun.'
        proof['Go_executed'] = False
    if args.mode == 'guard-main-world' and not args.preflight_only:
        proof['factory_mysql'] = factory_mysql
        proof['passed'] = (proof['passed'] and factory_mysql['removed_after_run'] and
            factory_mysql['SDK_removed_after_run'] and not factory_mysql['cleanup_errors'])
        proof['scope'] = 'Integrated original guard8172/Character/static-obstacle journey on actual factory-created MainWorld0 with one owner179 and exact normal/runtime/transform/spawn-route0; no second synthetic World, Program/login/global readiness or functional RAM acceptance.'
        proof['player_input_scope'] = 'Original GameNetwork TCP/Commons.Session and GameProtocolHandler OnConnect/OnReceive/OnDisconnect, fixture-preauthenticated Character, exact backend lease and original logout/SQL. Client sender thread is not attributed as the server Decode thread. No authentication/login, complete CSNotify/Program/GameService startup, anticheat or functional RAM acceptance.'
        proof['routing_scope'] = 'One actual MainWorld0 private owner and exact mapping0; prior native-sink/alias routing proof reused, not repeated.'
        runtime_log = run / 'guard-main-world' / 'go-runtime.jsonl'
        proof['Go_executed'] = runtime_log.is_file() and runtime_log.stat().st_size > 0
        bootstrap_path = run / 'guard-main-world' / 'main-world-bootstrap.json'
        bootstrap = read(bootstrap_path) if bootstrap_path.is_file() else None
        proof['actual_World_count'] = len(bootstrap['actual_world_ids']) if bootstrap else None
        proof['actual_owner_count'] = len(bootstrap['actual_owner_tickets']) if bootstrap else None
        host_stop_path = run / 'guard-main-world' / 'host-stop.json'
        host_start_path = run / 'guard-main-world' / 'host-startup-controls.json'
        proof['backend_host_startup_controls_executed'] = host_start_path.is_file()
        proof['backend_host_stop_evidence_present'] = host_stop_path.is_file()
        proof['backend_host_started'] = bool(bootstrap and bootstrap.get('host_started'))
        proof['Program_GameService_startup_executed'] = False
        proof['runtime_metrics'] = metrics_summary
        if args.application_bootstrap:
            app_path = reused_application_path or run / 'application-bootstrap/application-bootstrap.json'
            app = read(app_path) if app_path.is_file() else None
            if metrics is not None and metrics_summary is not None and app is not None:
                try:
                    metrics_summary = summarize_runtime_metrics(run, metrics.rows, metrics_summary, app)
                except Exception as error:
                    metrics_summary['measurement_accepted'] = False
                    metrics_summary.setdefault('errors', []).append(dict(phase='classify-final-metrics', error=repr(error)))
                    save(run / 'runtime-metrics-summary.json', metrics_summary)
                proof['runtime_metrics'] = metrics_summary
                proof['passed'] = proof['passed'] and metrics_summary['measurement_accepted']
            proof['application_bootstrap'] = application
            proof['application_bootstrap_result_present'] = app is not None
            proof['Program_entry_witness_present'] = app is not None
            proof['Program_ApplicationStarted_proven_in_source_run'] = bool(app and (app or {}).get('ApplicationStarted'))
            proof['Program_GameService_startup_executed'] = bool(not reused_application_path and app and (app or {}).get('ApplicationStarted'))
            proof['Go_executed_in_scene'] = proof['Go_executed']
            proof['Go_execution_in_application'] = 'see the actual host/worker observations in application-bootstrap.json; absent means unproved'
            proof['passed'] = proof['passed'] and bool(app and (app or {}).get('passed'))
            if args.application_bootstrap_only:
                proof['scope'] = 'Actual application with original canonical Character Create/Load/Select/Spawn/Notify/Completed, Game TCP movement, existing Go obstacle/chase/basic journey, death/EOF persistence and NPC return; explicit preauthenticated fixture, no Login/RSA/global physics/RAM claim. CharacterSelect leave80 is reused, not repeated by the combat exit.'
                proof['Go_executed_in_application'] = bool(app and (app or {}).get('H4_observation_event'))
                proof['Go_executed'] = proof['Go_executed_in_application']
                proof['actual_World_count'] = len(app['World_live']['actual_world_ids']) if app and (app or {}).get('World_live') else None
                proof['actual_owner_count'] = len((app or {}).get('zone_owners_before_stop') or []) if args.two_zones and app else 1 if app and (app or {}).get('owner_before_stop') else None
                proof['application_bootstrap_only'] = True
                proof['Scene_journey_reexecuted'] = False
                proof['frontend_regression_reexecuted'] = bool(args.level_read_control)
                proof['Go_executed_in_scene'] = False
                proof['player_input_scope'] = 'Actual original Character Create/Save/LoadAccount and Game TCP Select/Spawn/Notify/Completed/Move/Stop/EOF; explicit preauthenticated account, no Login/RSA authentication or anticheat acceptance.'
                proof['routing_scope'] = 'One actual MainWorld0 and existing owner179 using the installed original Program relay callbacks and existing configured static source; no mixed Native/Go routing or global physics acceptance.'
                canonical_path = run / 'application-bootstrap/canonical-character-session.json'
                canonical = ((app or {}).get('canonical_character') if app else None) or (read(canonical_path) if canonical_path.is_file() else {})
                log_path = run / 'application-bootstrap/run.log'
                log = log_path.read_text(encoding='utf-8', errors='replace') if log_path.is_file() else ''
                if not args.focus_scenario:
                    if source137_setup is not None:
                        actual_source137 = (app or {}).get('source137_actual_acquisition') or {}
                        proof['source137_actual_acquisition'] = actual_source137
                        held = (app or {}).get('route_unavailable_character') or {}
                        proof['route_unavailable_control_accepted'] = bool(held.get('passed') and (held.get('entry_control') or {}).get('passed'))
                        proof['route_unavailable_control'] = held.get('entry_control')
                        proof['passed'] = proof['passed'] and proof['route_unavailable_control_accepted']
                        proof['source137_actual_encounter_accepted'] = bool(actual_source137.get('passed') and (canonical.get('combat_journey') or {}).get('passed'))
                        proof['passed'] = proof['passed'] and proof['source137_actual_encounter_accepted']
                        proof['scope'] = 'Same actual Program/GameService/Main0 Scene: explicit original-source setup before NPC factory/Character Save, real World-Go Aim and source137 opaque acquisition, original geometry detour, World/Game Basic damage, canonical EOF and return. No live pose/HP/shape override, login/global native physics/full AI/RAM claim.'
                        proof['player_input_scope'] = 'Original canonical Create/Save/LoadAccount and TCP Select/Spawn/Notify/Completed/KeepAlive/EOF; static Player source goal, no Move stimulus or Login/RSA claim.'
                    if args.skill_families:
                        control = canonical.get('skill_families_control') or {}
                        proof['skill_families_control'] = control
                        proof['skill_families_accepted'] = bool(control.get('passed') and control.get('all_four_original_templates') and control.get('real_EOF_joined'))
                        proof['passed'] = proof['passed'] and proof['skill_families_accepted']
                        proof['scope'] = 'Actual Program/GameService/Main0, original canonical Character level55/TCP, four original World skill families, original child/Plot schedulers and cancellation/EOF joins. Existing optional Scene omitted; explicit typed SetTarget control, no autonomous AI/chase/return, Leap movement or functional RAM acceptance. Existing92 integrated journey remains separate evidence.'
                    if args.continuous_combat:
                        control = canonical.get('continuous_combat') or {}
                        proof['continuous_combat_control'] = control
                        proof['continuous_combat_accepted'] = bool(canonical.get('continuous_combat_enabled') is True and control.get('passed') and len(control.get('hits') or []) >= 2 and control.get('Player_alive_before_EOF') is True and control.get('TCP_same_live_connection') is True)
                        proof['passed'] = proof['passed'] and proof['continuous_combat_accepted']
                        proof['scope'] = 'Actual application, original CharacterManager.Create level55 candidate and same full-life canonical Player/TCP, at least two original World Basic applications and distinct observed HP decreases while alive; original EOF/SQL and NPC return. Repeated Basic2 is explicit World-authoritative cohort policy, not full native AI skill-list parity or a universal cooldown. No HP/stat/buff override, Login/global physics/RAM acceptance.'
                    if args.multi_guard:
                        proof['scope'] = 'Actual application, one Main0/owner179, two distinct original guard8172 slots and two canonical preauthenticated Characters; per-life chase/Basic/damage, independent EOF/return and shared navigation resources. No login/global physics/scale or memory saving claim.'
                    if args.repeat_guard:
                        proof['scope'] = 'Actual application, one Main0/owner, two sequential canonical preauthenticated Characters: first NPC A encounter completes; second Character remains alive/admitted across active-target retirement A and recreation B, then B reacquires the same Player and completes original World Basic/damage/EOF/return. Same-ID ABA only if observed from the original allocator. No deferred Basic, login/global physics/scale/RAM claim.'
                        proof['same_object_id_ABA_exercised'] = canonical.get('same_object_id_ABA_exercised')
                        proof['recreated_NPC_H4_ACK'] = canonical.get('NPC_B_H4_ACK')
                        active_retirement = canonical.get('active_NPC_retirement') or canonical.get('corpse_stop_control') or ((app or {}).get('repeated_guard_lifecycle_progress') or {}).get('active_NPC_retirement') or {}
                        proof['active_NPC_retirement'] = active_retirement
                        proof['active_scene_retirement_accepted'] = bool(active_retirement.get('passed'))
                        proof['passed'] = proof['passed'] and proof['active_scene_retirement_accepted']
                        if args.npc_live_retire_auto:
                            proof['scope'] = 'Actual canonical Player and A1 complete, active alive A2 exact Owner full retirement, existing Go alive-retire population +10 automatic B and SAME Player WorldBasic/EOF/return. Fixture config GM50 without kill/DoDie/098, no explicit Recreate/request_birth, no corpse/natural-expiry acceptance in this live-retire control.'
                            proof['npc_live_retire_auto_accepted'] = bool(canonical.get('npc_live_retire_auto') is True and active_retirement.get('passed') and active_retirement.get('live_retire_before', {}).get('NPC_Hp', 0) > 0 and active_retirement.get('live_retire_after_full_retire', {}).get('NPC_Hp', 0) > 0 and active_retirement.get('live_retire_automatic', {}).get('passed'))
                            proof['passed'] = proof['passed'] and proof['npc_live_retire_auto_accepted']
                        elif args.npc_forced_retire_death:
                            proof['scope'] = 'Actual canonical Game session and 054 TCP target; deterministic exact retirement reservation then original 098 body injected to GamePacket.Decode in the SAME World gate, original permission/Command/Kill/ReduceHp/DoDie. Full World removal with deadH4 ACK before RETIRE, one native-qualified population release, automatic B and same Player combat/EOF/return. 098 TCP ingress reused89, not reexecuted for this injected control; no retained-corpse/natural-expiry acceptance here.'
                            proof['npc_forced_retire_death_accepted'] = bool(canonical.get('npc_forced_retire_death') is True and active_retirement.get('passed') and active_retirement.get('GM_Game_Decode_stimulus', {}).get('injected_original_body_Decode_under_reserved_retire_gate') is True and active_retirement.get('GM_Game_Decode_stimulus', {}).get('body098_TCP') is False and active_retirement.get('forced_full_removal_completed', {}).get('passed') and active_retirement.get('forced_retire_death', {}).get('passed'))
                            proof['passed'] = proof['passed'] and proof['npc_forced_retire_death_accepted']
                        elif args.npc_corpse_stop:
                            control = canonical.get('corpse_stop_control') or active_retirement
                            proof['scope'] = 'Original GM GameTCP death, exact completed corpse/H4/ReplicaRETIRE, real canonical EOF and common SQL/session checks, then Host Stop before original corpse deadline while World remains live; original application SIGTERM joins afterward. No B combat/return or natural-expiry acceptance in this control.'
                            proof['npc_corpse_stop_control'] = control
                            proof['npc_corpse_stop_accepted'] = bool(canonical.get('npc_corpse_stop') is True and control.get('passed') and control.get('GM_Game_TCP_stimulus') and control.get('corpse_stop_EOF_ready') and control.get('after_Stop_before_SIGTERM', {}).get('passed'))
                            proof['passed'] = proof['passed'] and proof['npc_corpse_stop_accepted']
                        elif args.npc_death_respawn:
                            proof['scope'] = 'Actual application with explicit GM50 fixture and original GameTCP054/098 kill command/ReduceCurrentHp/DoDie; native-qualified Go death+10s automatic population, separate original World corpse/loot deadline, same canonical Player and B combat/EOF/return, then natural corpse expiry. Not ordinary learned-player skill, native corpse AI or memory acceptance.'
                            proof['npc_death_respawn_accepted'] = bool(canonical.get('npc_death_respawn') is True and active_retirement.get('passed') and active_retirement.get('GM_Game_TCP_stimulus') and active_retirement.get('corpse_A_and_live_B_coexistence', {}).get('passed') and active_retirement.get('natural_corpse_expiry', {}).get('passed'))
                            proof['passed'] = proof['passed'] and proof['npc_death_respawn_accepted']
                    if args.two_zones:
                        composition=(app or {}).get('two_zone_composition') or {}
                        proof['two_zone_composition']=composition
                        proof['two_zone_composition_accepted']=bool(composition.get('passed') and composition.get('same_Main0') and composition.get('same_worker') and composition.get('independent_EOF'))
                        proof['passed']=proof['passed'] and proof['two_zone_composition_accepted']
                        proof['scope']='Actual single Program/GameService/Main0 and ONE Go worker, owners179/142, original canonical Players and independent EOF/SQL/capture/cleanup.179 retains original137 movement/World damage;142 is birth/H4/Player authority ONLY with Scene absent pending original static geometry admission. No two-zone AI/physics equivalence, RAM saving, Login or scale acceptance.'
                        if second_motion is not None:
                            second_canonical=(app or {}).get('secondary_zone_character') or {}
                            second_combat=second_canonical.get('combat_journey') or {}
                            proof['second_zone_combat_journey']=second_combat
                            proof['two_original_source_scenes_accepted']=bool(composition.get('two_original_source_scenes_executed') and
                                composition.get('secondary_Scene_enabled') and second_canonical.get('passed') and second_combat.get('passed') and
                                second_combat.get('manual_NPC_movement_skill_or_HP') is False)
                            proof['passed']=proof['passed'] and proof['two_original_source_scenes_accepted']
                            proof['scope']='Actual single Program/GameService/Main0 and one Go worker with owners179/142: both qualified original source Scenes run canonical Players, movement, World/Game Basic damage, exact EOF/SQL and return.142 source motion channel10107 excludes fresh native area class5; initial compiled-archive road profile, no arbitrary callbacks/class overrides. No full native AI/physics, buoyancy, Login, scale or functional RAM saving acceptance.'
                    if args.level_read_control:
                        proof['level_read_control_accepted'] = level_read_controls_accepted(app or {}, args.two_zones)
                        proof['passed'] = proof['passed'] and proof['level_read_control_accepted']
                    proof['canonical_combat_journey'] = canonical.get('combat_journey')
                    proof['canonical_combat_journey_executed'] = bool(canonical.get('combat_journey'))
                    proof['canonical_CharacterSelect_leave80_reexecuted'] = False
                    log_path = run / 'application-bootstrap/run.log'
                    log = log_path.read_text(encoding='utf-8', errors='replace') if log_path.is_file() else ''
                    canonical_sessions = canonical.get('character_sessions', []) if args.multi_guard or args.repeat_guard or args.skill_families else ([(app or {}).get('route_unavailable_character') or {}, canonical]+([(app or {}).get('secondary_zone_character') or {}] if args.two_zones else []) if source137_setup is not None else [canonical])
                    if roaming3497 is not None:
                        canonical_sessions.append((app or {}).get('roaming3497_character') or {})
                        roaming_session=(app or {}).get('roaming3497_character') or {}
                        roaming_control=roaming_session.get('entry_control') or {}
                        proof['original3497_roaming_accepted']=bool(roaming_session.get('passed') and roaming_control.get('passed') and
                            (roaming_control.get('retained_for_original_combat_death') if args.roaming_death_respawn else roaming_control.get('retirement_joined')) and roaming_control.get('Player_EOF_joined') and
                            roaming_control.get('manual_NPC_pose_HP_target_or_skill') is False)
                        proof['roaming3497_character']=roaming_session
                        proof['passed']=proof['passed'] and proof['original3497_roaming_accepted']
                        if args.reactive_roaming3497:
                            reactive=roaming_control.get('reactive_combat') or {}
                            proof['original3497_reactive_accepted']=bool(reactive.get('passed') and reactive.get('damage_seen') and
                                reactive.get('World_target_seen') and reactive.get('original_NPC_Basic_damage_seen') and
                                reactive.get('return_completed') and reactive.get('Player_EOF_joined') and
                                reactive.get('manual_pose_HP_target_aggro_skill_or_level_assignment') is False)
                            proof['passed']=proof['passed'] and proof['original3497_reactive_accepted']
                            retarget=reactive.get('two_source_retarget') or {}
                            second_canonical=retarget.get('second_canonical_session') or {}
                            canonical_sessions.append(second_canonical)
                            proof['original3497_two_source_retarget_accepted']=bool(retarget.get('passed') and
                                retarget.get('second_EOF_joined') and retarget.get('surviving_first_target_confirmed') and
                                retarget.get('manual_HP_pose_target_credit_or_skill_assignment') is False and
                                second_canonical.get('passed') and second_canonical.get('canonical_EOF',{}).get('disconnect_completion_joined'))
                            proof['passed']=proof['passed'] and proof['original3497_two_source_retarget_accepted']
                            proof['original3497_inactive_source_EOF_accepted']=bool(proof['original3497_two_source_retarget_accepted'] and
                                retarget.get('first_attention_reacquired_before_EOF') and retarget.get('inactive_source_EOF') and
                                retarget.get('first_credit_before_inactive_EOF') == retarget.get('first_credit_after_second_EOF') and
                                (retarget.get('second_credit_before_inactive_EOF') or {}).get('Damage',0)>0)
                            proof['passed']=proof['passed'] and proof['original3497_inactive_source_EOF_accepted']
                            if args.reactive_roaming3497_return_only:
                                proof['original3497_long_return_accepted'] = bool(proof['original3497_reactive_accepted'] and
                                    reactive.get('return_only_control') is True and
                                    reactive.get('before_EOF_distance_to_observed_attack_position_m', 0) > 3 and
                                    reactive.get('translated_return_steps_after_ClearTarget', 0) >= 3 and
                                    reactive.get('translated_return_distance_after_ClearTarget_m', 0) > .5 and
                                    reactive.get('observed_return_displacement_m', 0) > .5)
                                proof['passed'] = proof['passed'] and proof['original3497_long_return_accepted']

                    # A failed application can stop before publishing the aggregate.
                    # Preserve that terminal/primary and missing evidence in proof,
                    # rather than raising an unrelated post-run count assertion.
                    if solo_inputs:
                        armed_case = solo_inputs['spawn']['template_id'] in (1599,551,7648)
                        source_scope = (f"Original{solo_inputs['spawn']['template_id']} owner{solo_inputs['owner_zone_id']}: source-qualified idle movement then original canonical Damage/World target/Basic, translated return and exact EOF/SQL/retirement; no new two-source retarget acceptance." if armed_case else 'Original3626/4643/type3523 owner178: source-qualified idle movement and protected in-range CS/SC Fired without damage/aggro, exact EOF/SQL/retirement; no3626 reactive combat acceptance.')
                        proof['scope'] = 'Actual Program/GameService/Main0 and one Go worker, preserving both8172 scenes and original3497 retarget/EOF/return. ' + source_scope + ' No full AI/physics equivalence, Login, scale or functional RAM saving acceptance.'
                        proof['World_mutation_exclusion'] = 'Actual cold factory MainWorld0 shared by original CS Decode, region tick and Go dispatch; the configured source owners use the same World gate. No crossWorld claim.'
                        proof['routing_scope'] = 'Existing original Program relay callbacks for owners179/142 and the exact original source binding in MainWorld0; no mixed Native/Go routing or global physics acceptance.'
                        other_session = (app or {}).get('other_solo_roaming_character') or {}
                        control = other_session.get('entry_control') or {}
                        canonical_sessions.append(other_session)
                        proof['other_solo_roaming_character'] = other_session
                        combat = control.get('reactive_combat') or {}
                        other_outcome = (combat.get('passed') and combat.get('damage_seen') and combat.get('World_target_seen') and
                            combat.get('original_NPC_Basic_damage_seen') and combat.get('return_completed') and combat.get('Player_EOF_joined') and
                            control.get('new_reactive_combat_accepted')) if armed_case else (
                            control.get('legal_attack_rejected') and bool(control.get('protected_attack_range')))
                        proof['other_reactive_combat_accepted'] = bool(other_outcome) if armed_case else None
                        proof['other_solo_roaming_accepted'] = bool(other_session.get('passed') and control.get('passed') and
                            control.get('retirement_joined') and control.get('Player_EOF_joined') and
                            other_outcome and control.get('unprovoked_idle_World_movement') and
                            bool(control.get('original_SC_Fired')) and
                            control.get('manual_NPC_pose_HP_target_or_skill') is False and
                            len((app or {}).get('zone_owners_after_stop') or []) == (2 if solo_inputs['owner_zone_id']==179 else 3))
                        proof['passed'] = proof['passed'] and proof['other_solo_roaming_accepted']
                    if args.roaming_death_respawn:
                        death_session = (app or {}).get('roaming_death_respawn_character') or {}
                        canonical_sessions.append(death_session)
                        lifecycle = death_session.get('entry_control') or {}
                        proof['roaming_death_respawn_accepted'] = bool(death_session.get('passed') and lifecycle.get('passed') and bool(lifecycle.get('original_SC_Fired')) and
                            lifecycle.get('original50s_deadline_verified') and lifecycle.get('natural_corpse_expiry') and
                            lifecycle.get('fresh_roaming_cycle') and lifecycle.get('exact_B_retirement_joined') and
                            lifecycle.get('Player_EOF_joined') and lifecycle.get('manual_NPC_pose_HP_target_or_DoDie') is False and
                            lifecycle.get('GM_command_used') is False)
                        proof['passed'] = proof['passed'] and proof['roaming_death_respawn_accepted']
                    expected_sessions = (5 if args.reactive_roaming3497 else 4 if roaming3497 is not None else 7 if args.skill_families else 3 if args.two_zones else 2 if args.multi_guard or args.repeat_guard or source137_setup is not None else 1) + bool(solo_inputs) + args.roaming_death_respawn
                else:
                    control = canonical.get('entry_control') or {}
                    canonical_sessions = [canonical]
                    expected_sessions = 1
                    if args.focus_scenario == 'roaming-lifecycle':
                        focused_accepted = bool(control.get('passed') and control.get('original50s_deadline_verified') and
                            control.get('natural_corpse_expiry') and control.get('fresh_roaming_cycle') and
                            control.get('exact_B_retirement_joined') and control.get('Player_EOF_joined') and
                            control.get('original_SC_Fired') and control.get('GM_command_used') is False and
                            control.get('manual_NPC_pose_HP_target_or_DoDie') is False)
                        proof['roaming_death_respawn_accepted'] = focused_accepted
                    elif args.focus_scenario == 'aggressive-roaming':
                        focused_accepted = bool(control.get('passed') and control.get('Direct_before_Damage') and
                            control.get('original_NPC_Basic_damage_seen') and control.get('pursuit_around_retained_obstacle') and
                            control.get('return_completed') and control.get('Player_EOF_joined') and control.get('retirement_joined') and
                            control.get('NPC_retired') and control.get('manual_NPC_pose_HP_target_aggro_skill_or_level_assignment') is False)
                        proof['aggressive_roaming_accepted'] = focused_accepted
                        if args.aggressive_roaming_neighbor:
                            population=canonical.get('original_population') or {}
                            qualified=bool(population.get('passed') and population.get('schema')=='original-aggressive-mixed-population-v1' and
                                population.get('simultaneous_original_NPCs')==2 and population.get('extra_retirement_joined') and
                                population.get('manual_NPC_pose_HP_target_or_skill') is False and population.get('shared_immutable_static') and
                                population.get('extra_combat_or_return_claimed') is False)
                            proof['aggressive_roaming_population_accepted']=qualified
                            focused_accepted=focused_accepted and qualified
                    elif args.focus_scenario == 'hold-lifecycle':
                        defeats = canonical.get('preceding_defeated_Player_sessions') or []
                        defeats_valid = hold_lifecycle_defeats_accepted(canonical,7669 if crossarm_inputs else 10584 if armed_hold_inputs else 3484)
                        canonical_sessions.extend(defeats if isinstance(defeats, list) else [])
                        expected_sessions = 1 + len(defeats) if isinstance(defeats, list) else -1
                        deadline_key='original56s_deadline_verified' if crossarm_inputs else 'original54s_deadline_verified' if armed_hold_inputs else 'original45s_deadline_verified'
                        focused_accepted = bool(control.get('passed') and control.get(deadline_key) and
                            control.get('natural_corpse_expiry') and control.get('fresh_hold_state') and
                            control.get('exact_B_retirement_joined') and control.get('Player_EOF_joined') and
                            control.get('original_SC_Fired') and control.get('GM_command_used') is False and
                            control.get('manual_NPC_pose_HP_target_or_DoDie') is False and defeats_valid)
                        proof['preceding_defeated_Players_accepted'] = defeats_valid
                        proof['hold_death_respawn_accepted'] = focused_accepted
                        if crossarm_inputs:
                            posture=control.get('fresh_original_posture') or {}
                            focused_accepted=bool(focused_accepted and control.get('NPC_template_id')==7669 and
                                posture.get('AnimActionId')==50 and posture.get('GameDefaultPostureActiveLab') is True and
                                posture.get('body_hex')=='04003200000001' and (control.get('original_corpse_posture') or {}).get('forced_None') is False)
                            proof['hold_crossarm_death_respawn_accepted']=focused_accepted
                            proof['hold_death_respawn_accepted']=focused_accepted
                        elif armed_hold_inputs:
                            focused_accepted=bool(focused_accepted and control.get('NPC_template_id')==10584 and
                                control.get('fresh_None_posture') and control.get('posture_action_ACKs')==[] and
                                control.get('Game_private_posture_marker_not_assigned_or_compared_to_Go') is True and
                                (control.get('original_corpse_posture') or {}).get('forced_None') is False)
                            proof['hold_armed_no_posture_death_respawn_accepted']=focused_accepted
                            proof['hold_death_respawn_accepted']=focused_accepted
                    else:
                        reactive = control.get('reactive_combat') or {}
                        focused_accepted = bool(control.get('passed') and control.get('retirement_joined') and
                            control.get('Player_EOF_joined') and reactive.get('passed') and reactive.get('damage_seen') and
                            reactive.get('World_target_seen') and reactive.get('original_NPC_Basic_damage_seen') and
                            reactive.get('return_completed') and reactive.get('manual_pose_HP_target_aggro_skill_or_level_assignment') is False)
                        if args.focus_scenario == 'hold-position':
                            focused_accepted = bool(focused_accepted and control.get('hold_position_restored') and
                                control.get('original_idle_direction_restored') and control.get('NPC_retired'))
                            if armed_hold_inputs and not hold_population:
                                proof['hold_armed_no_posture_combat_accepted']=bool(focused_accepted and reactive.get('NPC_template_id')==10584 and
                                    reactive.get('translated_return_after_ClearTarget') and control.get('original_None_posture_preserved') and
                                    control.get('posture_action_ACKs')==[] and control.get('Game_private_posture_marker_not_assigned_or_compared_to_Go') is True)
                                focused_accepted=proof['hold_armed_no_posture_combat_accepted']
                            if hold_population or no_posture_inputs:
                                population = canonical.get('original_population') or {}
                                mixed = bool(hold_population and no_posture_inputs)
                                combined = bool(mixed and armed_hold_inputs)
                                expected_schema = 'original-multi-ai-population-v1' if multi_ai_population else 'original-hold-priest-population-v1' if priest_inputs else 'original-hold-multi-owner-population-v1' if combined else 'original-hold-mixed-population-v1' if mixed else 'original-hold-population-v1' if hold_population else 'original-hold-no-posture-population-v1'
                                additional_defined = sum(len(g['Spawns']) for g in defined_certificate['Groups']) if defined_hold else 0
                                expected_count = 14+additional_defined if multi_ai_population else (12 if armed_population_route else 10 if crossarm_population_route else 9 if priest_population_route else 6) if priest_inputs else 5 if combined else 4 if mixed else 3 if hold_population else 2
                                accepted = bool(population.get('passed') and population.get('schema') == expected_schema and
                                    population.get('simultaneous_original_NPCs') == expected_count and population.get('extra_retirement_joined') and
                                    len(population.get('extra_lives') or []) == expected_count-1 and len(population.get('extra_RETIRE_ACKs') or []) == expected_count-1 and
                                    population.get('extra_combat_or_return_claimed') is False and population.get('manual_NPC_pose_HP_target_or_skill') is False)
                                if no_posture_inputs:
                                    accepted = bool(accepted and population.get('absent_default_posture_verified') and population.get('extra_posture_action_ACKs') == [] and
                                        population.get('Game_private_posture_marker_not_assigned_or_compared_to_Go') is True)
                                    proof['hold_no_posture_accepted'] = accepted
                                if hold_population: proof['hold_population_accepted'] = accepted
                                if mixed: proof['hold_mixed_population_accepted'] = accepted
                                if combined:
                                    accepted = bool(accepted and population.get('owner_zone_ids')==([179,142,149]+list(dict.fromkeys(g.get('OwnerZoneID',179) for g in defined_certificate['Groups'] if g.get('OwnerZoneID',179) not in [179,142,149])) if multi_ai_population and defined_hold else [179,142,149] if multi_ai_population else [179,142]) and len(population.get('absent_default_posture_lives') or [])==(4 if armed_population_route else 2))
                                    proof['hold_armed_no_posture_population_accepted'] = accepted
                                    if priest_inputs: proof['hold_priest_population_accepted'] = accepted
                                    proof['hold_mixed_population_accepted'] = accepted
                                if multi_ai_population:
                                    accepted=bool(accepted and population.get('hold_original_NPCs')==12+additional_defined and population.get('roaming_original_NPCs')==2 and
                                        len(population.get('roaming_lives') or [])==2 and population.get('roaming_posture_action_ACKs')==[] and
                                        min((population.get('distinct_roaming_World_positions') or {'missing':0}).values())>=4)
                                    proof['multi_ai_population_accepted']=accepted
                                    if defined_hold:
                                        expected_descriptors = hold_defined_fist_descriptors(defined_certificate)
                                        accepted = bool(accepted and population.get('defined_fist3_descriptors')==expected_descriptors)
                                        proof['hold_defined_fist3_population_accepted']=accepted
                                focused_accepted = focused_accepted and accepted
                        if crossarm_inputs:
                            cross=canonical.get('crossarm_character') or {};cc=cross.get('entry_control') or {};rc=cc.get('reactive_combat') or {}
                            canonical_sessions.append(cross);expected_sessions+=1
                            wire_path=run/'application-bootstrap/hold-crossarm/hold-position.json'
                            wire=read(wire_path) if wire_path.is_file() else {}
                            idle_states=[wire.get('idle_before_Character') or {},wire.get('idle_after_return') or {}]
                            wire_ok=all(row.get('AnimActionId')==50 and row.get('ModelPostureType')==4 and row.get('GameDefaultPostureActiveLab') is True and row.get('posture_body_hex')=='04003200000001' for row in idle_states)
                            disabled=any(row.get('AnimActionId')==50 and row.get('GameDefaultPostureActiveLab') is False for row in rc.get('World_samples') or [])
                            accepted=bool(cross.get('passed') and cc.get('passed') and cc.get('Player_EOF_joined') and cc.get('retirement_joined') and cc.get('NPC_retired') and
                                cc.get('hold_position_restored') and cc.get('original_idle_direction_restored') and rc.get('NPC_template_id')==7669 and
                                all(rc.get(key) for key in ('passed','damage_seen','World_target_seen','original_NPC_Basic_damage_seen','return_completed','translated_return_after_ClearTarget')) and
                                rc.get('manual_pose_HP_target_aggro_skill_or_level_assignment') is False and wire_ok and disabled)
                            proof['hold_crossarm_combat_accepted']=accepted;proof['hold_crossarm_posture_wire_state_verified']=wire_ok and disabled
                            proof['hold_original_templates_exercised']=[3484,7669]
                            focused_accepted=focused_accepted and accepted
                        if args.focus_scenario == 'aggro-two-players':
                            retarget = reactive.get('two_source_retarget') or {}
                            second_session = retarget.get('second_canonical_session') or {}
                            canonical_sessions.append(second_session)
                            expected_sessions = 2
                            focused_accepted = bool(focused_accepted and retarget.get('passed') and
                                retarget.get('surviving_first_target_confirmed') and retarget.get('inactive_source_EOF') and second_session.get('passed'))
                    proof['focus_scenario'] = args.focus_scenario
                    proof['scenarios_executed'] = (app or {}).get('scenarios_executed') or []
                    proof['default_regressions_reexecuted'] = False
                    proof['focused_scenario_accepted'] = focused_accepted
                    proof['scope'] = 'Actual original Program/Main0 focused ' + args.focus_scenario + ': authentic canonical entry and selected original state transitions, exact EOF/SQL and all-owner/worker cleanup. Omitted default scenes, global readiness and functional RAM saving are not accepted by this run.'
                    proof['routing_scope'] = 'Configured Main0 owners share the actual worker; no omitted scene gameplay or full multi-zone population acceptance.'
                    proof['passed'] = bool(proof['passed'] and focused_accepted and proof['scenarios_executed'] == [args.focus_scenario])
                if solo_population:
                    population = ((app or {}).get('canonical_character') or {}).get('original_population') or {}
                    proof['original_population'] = population
                    proof['population_fixture_lua_seed'] = args.population_lua_seed
                    proof['population_native_RNG_replay_claimed'] = False
                    expected_population=len(solo_inputs.get('source_cohort',[])) if solo_inputs and solo_inputs.get('source_cohort') else 2
                    proof['original_population_accepted'] = bool(population.get('passed') and population.get('simultaneous_original_NPCs') == expected_population and population.get('extra_retirement_joined'))
                    proof['passed'] = bool(proof['passed'] and proof['original_population_accepted'])
                canonical_session_count_valid = len(canonical_sessions) == expected_sessions
                proof['canonical_session_count_valid'] = canonical_session_count_valid
                proof['canonical_application_primary_error'] = (app or {}).get('primary_error') if app else None
                tail_logs = []
                for session in canonical_sessions:
                    character_id = session.get('canonical_entry', {}).get('character', {}).get('Id')
                    character_name = session.get('character_name', 'Probehero')
                    markers = [r'CSSpawnCharacterPacket faction=\S+ premiumGrade=\d+',
                        rf'NotifyInGame: {re.escape(character_name)} \({character_id}\) zoneAuth=',
                        rf'NotifyInGameCompleted SubZoneId .*{re.escape(character_name)} \({character_id}\) mirrorStream armed']
                    matches = [re.search(pattern, log) for pattern in markers]
                    positions = [match.start() if match else -1 for match in matches]
                    dispatch_errors = [line for line in log.splitlines() if re.search(
                        r'C2S dispatch of .* threw:|C2S RAW .*UNKNOWN|\bFATAL\b|Unhandled exception', line)]
                    # Actual final packets, a released World gate and original
                    # handler tails remain required for each distinct Character.
                    entry_errors = [line for line in log[max(positions[0], 0):].splitlines()
                        if re.search(r'\bERROR\b', line)] if positions[0] >= 0 else []
                    tails = session.get('canonical_entry', {})
                    tail_log = dict(marker_positions=positions, ordered=all(p >= 0 for p in positions) and positions == sorted(positions),
                        character_id=character_id, character_name=character_name, caught_dispatch_or_terminal_errors=dispatch_errors,
                        errors_after_spawn_tail=entry_errors,
                        Notify_tail_sequence=tails.get('Notify_tail_sequence'),
                        Completed_CraftOrder_tail_sequence=tails.get('Completed_CraftOrder_tail_sequence'),
                        log_SHA256=H(log_path.read_bytes()) if log_path.is_file() else None)
                    tail_log['passed'] = (tail_log['ordered'] and not dispatch_errors and not entry_errors and
                        bool(tail_log['Notify_tail_sequence']) and bool(tail_log['Completed_CraftOrder_tail_sequence']))
                    tail_logs.append(tail_log)
                proof['canonical_handler_tail_log_validation'] = tail_logs if args.multi_guard or args.repeat_guard or args.skill_families or source137_setup is not None else tail_logs[0]
                proof['multi_guard'] = args.multi_guard
                proof['repeat_guard'] = args.repeat_guard
                proof['canonical_character_sessions'] = canonical_sessions if args.multi_guard or args.repeat_guard or args.skill_families or source137_setup is not None else None
                proof['passed'] = (proof['passed'] and bool(canonical.get('passed')) and canonical_session_count_valid and bool(tail_logs) and
                    all(t['passed'] for t in tail_logs) and all(bool(s.get('passed')) and bool(s.get('entry_control' if s.get('entry_control') else 'skill_families_control' if args.skill_families else 'combat_journey', {}).get('passed')) for s in canonical_sessions))
    if args.go_runtime_diagnostics:
        profile_dir = run / 'go-runtime-profile'
        diagnostics = dict(enabled=True, passed=False, scope='Opt-in whole-worker CPU and sampled heap; profiling overhead present; no forced GC, no steady-combat or Native-saving claim')
        try:
            files = {}
            for name in ('memory.jsonl', 'cpu.pb.gz', 'heap.pb.gz'):
                path = profile_dir / name
                assert path.is_file() and 0 < path.stat().st_size <= 16 * 1024 * 1024, name
                files[name] = dict(bytes=path.stat().st_size, SHA256=H(path.read_bytes()))
                if name.endswith('.gz'):
                    with gzip.open(path, 'rb') as compressed:
                        raw = compressed.read(16 * 1024 * 1024 + 1)
                    assert 0 < len(raw) <= 16 * 1024 * 1024, name
            samples = [json.loads(line) for line in (profile_dir / 'memory.jsonl').read_text(encoding='utf-8').splitlines()]
            metadata = samples[0]
            memory = samples[1:]
            assert metadata['schema'] == 'aa10-go-runtime-diagnostics-v1' and metadata['forced_gc'] is False
            assert len(memory) >= 3 and memory[0]['phase'] == 'initial' and memory[-1]['phase'] == 'final'
            assert any(row['phase'] == 'periodic' for row in memory)
            assert all(row['kind'] == 'memory' and row['memory']['Sys'] >= row['memory']['HeapSys'] for row in memory)
            assert all(a['elapsed_ns'] < b['elapsed_ns'] for a, b in zip(memory, memory[1:]))
            worker_pids = {process['pid'] for row in metrics.rows for process in (row.get('snapshot') or {}).get('processes', []) if process.get('role') == 'go_worker' and process.get('identity_valid')}
            assert worker_pids == {metadata['pid']}, (worker_pids, metadata['pid'])
            diagnostics.update(passed=True, files=files, metadata=metadata, memory_samples=len(memory))
        except Exception as error:
            diagnostics['error'] = repr(error)
        proof['Go_runtime_diagnostics'] = diagnostics
        proof['passed'] = proof['passed'] and diagnostics['passed']
    if args.preflight_only:
        preflight_path = run / 'preflight' / 'preflight.json'
        preflight = read(preflight_path) if preflight_path.is_file() else None
        build_start, build_end = run / 'build-start-seconds.txt', run / 'build-end-seconds.txt'
        proof.update(preflight_only=True, preflight=preflight, cleanup=preflight_cleanup,
            focus_scenario=args.focus_scenario, requested_character_level=args.character_level,
            scenarios_executed=[], World_started=False, MySQL_started=False, simulated_actors=0,
            player_input_scope=None, routing_scope=None, World_mutation_exclusion=None,
            scope='Original shared runtime/configuration and canonical character source validators only. No World/MySQL startup, live state, gameplay or omitted scenario acceptance.',
            phase_seconds={'build': int(build_end.read_text())-int(build_start.read_text()) if build_end.is_file() else None,
                'source_validation': preflight.get('phase_seconds') if preflight else None})
        proof['passed'] = bool(proof['passed'] and preflight and preflight.get('passed') and
            not preflight.get('World_started') and not preflight.get('MySQL_started') and
            preflight_cleanup and preflight_cleanup['SDK_removed_after_run'] and not preflight_cleanup['cleanup_errors'])
    save(run / 'proof.json', proof)
    if proof['passed']:
        save(OUT / (('preflight-proof-latest.json' if args.preflight_only else args.mode + '-proof-latest.json') if args.mode else ('supplement-proof-latest.json' if args.supplement else 'proof-latest.json')), proof)
    print(json.dumps({k: proof[k] for k in ('passed', 'exit_code', 'seconds', 'run_relative', 'base', 'level_read_control_accepted') if k in proof}), flush=True)
    if not proof['passed']:
        raise SystemExit(result.returncode or 1)


if __name__ == '__main__':
    main()
