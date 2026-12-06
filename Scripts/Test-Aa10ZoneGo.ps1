[CmdletBinding()]
param(
    [ValidateRange(1, 60)][int]$FuzzSeconds = 5,
    [switch]$SkipImageBuild,
    [switch]$WithRetailCatalog,
    [switch]$WithRetailGeometry,
    [switch]$WithRetailTerrain,
    [switch]$WithRetailNavigation,
    [switch]$WithRetailAreas,
    [switch]$WithNpcIntegration,
    [switch]$WithNpcMotion,
    [switch]$WithNpcPath,
    [switch]$WithNpcPopulation,
    [switch]$WithNpcBirth,
    [switch]$WithNpcRearm,
    [switch]$WithSpawnSchedule,
    [switch]$WithSourceLifecycle,
    [switch]$WithTemporalLifecycle,
    [switch]$WithSignalContracts,
    [switch]$WithNpcContext,
    [switch]$WithSourceControl,
    [switch]$WithControlledSource,
    [switch]$WithSpawnerSignals,
    [switch]$WithImmediateSignals,
    [switch]$WithSpawnerTime,
    [switch]$WithWorldClock,
    [switch]$WithPersistentBootstrap,
    [switch]$WithPersistentLifecycle,
    [switch]$WithWorldIntegration
)

$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
$aa10Root = Split-Path -Parent (Split-Path -Parent $repoRoot)
$moduleRoot = Join-Path $repoRoot 'AAEmu.ZoneGo'
$artifactRoot = Join-Path $aa10Root 'artifacts\zonego'
$referenceRoot = Join-Path $artifactRoot 'wire-reference'
$cacheRoot = Join-Path $artifactRoot 'go-cache'
$goImage = 'golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280'
$sdkImage = 'sha256:7dc8b4e3c693398da8c3a63b1258ada26a6b2dd0f8e388ebe3720ed719491458'
$pythonImage = 'sha256:67fd5f7b4b120eaa3308775fe87aff98a2492287576bd6656ef785d54a1b5605'
$workerImage = 'aaemu10-zonego:lab'
$taskDrive = (Get-Item -LiteralPath $repoRoot).PSDrive.Name
$freeBefore = (Get-PSDrive -Name $taskDrive).Free
if ($freeBefore -lt 10GB) { throw 'Less than 10 GiB free on the project drive; stop before writing build artifacts.' }
New-Item -ItemType Directory -Force -Path $referenceRoot, $cacheRoot | Out-Null
$logPath = Join-Path $artifactRoot 'validation-latest.log'
$manifestPath = Join-Path $artifactRoot 'validation-latest.json'
Set-Content -LiteralPath $logPath -Value 'ZoneGo validation: container-only; no existing service lifecycle changes.' -Encoding utf8
$startedAt = [DateTime]::UtcNow.ToString('o')
$stages = [System.Collections.Generic.List[string]]::new()

function Invoke-DockerChecked {
    param([Parameter(Mandatory)][string[]]$DockerArguments)
    # Windows PowerShell 5 treats Docker's ordinary stderr progress as errors.
    # Check the native exit code explicitly instead of failing on progress text.
    $ErrorActionPreference = 'Continue'
    & docker @DockerArguments 2>&1 | ForEach-Object {
        if ($_ -is [System.Management.Automation.ErrorRecord]) {
            if ($_.Exception.Message) { $_.Exception.Message }
        } else { $_.ToString() }
    } | ForEach-Object {
        # Tee-Object in Windows PowerShell 5 appends UTF-16 to the UTF-8 file.
        Add-Content -LiteralPath $logPath -Value $_ -Encoding utf8
        $_
    }
    if ($LASTEXITCODE -ne 0) { throw "Docker stage failed (exit $LASTEXITCODE); inspect $logPath" }
}

$succeeded = $false
Push-Location $repoRoot
try {
    & python (Join-Path $PSScriptRoot 'AuditAa10ZoneGoContracts.py') --check
    if ($LASTEXITCODE -ne 0) { throw 'Source inventory differs; inspect before regenerating.' }
    $stages.Add('source-inventory')
    Invoke-DockerChecked -DockerArguments @('image', 'inspect', $goImage, '--format', '{{.Id}}')
    Invoke-DockerChecked -DockerArguments @('image', 'inspect', $sdkImage, '--format', '{{.Id}}')
    $sdkCommon = @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '1g',
        '-e', 'DOTNET_CLI_TELEMETRY_OPTOUT=1', '-e', 'DOTNET_SKIP_FIRST_TIME_EXPERIENCE=1',
        '-v', "${repoRoot}:/src:ro", '-v', "${referenceRoot}:/out", '-w', '/src', $sdkImage)
    Invoke-DockerChecked -DockerArguments ($sdkCommon + @('dotnet', 'build',
        'Tools/AA10ZoneGoWireFixtures/AA10ZoneGoWireFixtures.csproj', '-c', 'Release',
        '--artifacts-path', '/out', '--configfile', '/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config'))
    Invoke-DockerChecked -DockerArguments ($sdkCommon + @('dotnet',
        '/out/bin/AA10ZoneGoWireFixtures/release/AA10ZoneGoWireFixtures.dll', '/out/wire-fixtures.json'))
    Copy-Item -LiteralPath (Join-Path $referenceRoot 'wire-fixtures.json') -Destination (Join-Path $moduleRoot 'internal\wire\testdata\wire-fixtures.json')
    $stages.Add('production-csharp-wire-fixtures')
    $bootstrapRoot = Join-Path $artifactRoot 'bootstrap'
    New-Item -ItemType Directory -Force -Path $bootstrapRoot | Out-Null
    $bootstrapSdk = @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '1g',
        '-e', 'DOTNET_CLI_TELEMETRY_OPTOUT=1', '-v', "${repoRoot}:/src:ro", '-v', "${bootstrapRoot}:/out", '-w', '/src', $sdkImage)
    Invoke-DockerChecked -DockerArguments ($bootstrapSdk + @('dotnet', 'build',
        'Tools/AA10ZoneGoBootstrapFixtures/AA10ZoneGoBootstrapFixtures.csproj', '-c', 'Release', '--artifacts-path', '/out',
        '--configfile', '/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config'))
    Invoke-DockerChecked -DockerArguments ($bootstrapSdk + @('dotnet',
        '/out/bin/AA10ZoneGoBootstrapFixtures/release/AA10ZoneGoBootstrapFixtures.dll', '/src', '/out/bootstrap-fixtures.json'))
    Copy-Item -LiteralPath (Join-Path $bootstrapRoot 'bootstrap-fixtures.json') -Destination (Join-Path $moduleRoot 'internal\bootstrap\testdata\bootstrap-fixtures.json')
    $stages.Add('production-csharp-bootstrap-fixtures')
    $lifecycleRoot = Join-Path $artifactRoot 'lifecycle'
    New-Item -ItemType Directory -Force -Path $lifecycleRoot | Out-Null
    $lifecycleSdk = @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '512m',
        '-e', 'DOTNET_CLI_TELEMETRY_OPTOUT=1', '-v', "${repoRoot}:/src:ro", '-v', "${lifecycleRoot}:/out", '-w', '/src', $sdkImage)
    Invoke-DockerChecked -DockerArguments ($lifecycleSdk + @('dotnet', 'build',
        'Tools/AA10ZoneGoLifecycleProbe/AA10ZoneGoLifecycleProbe.csproj', '-c', 'Release', '--artifacts-path', '/out',
        '--configfile', '/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config'))
    Invoke-DockerChecked -DockerArguments ($lifecycleSdk + @('dotnet',
        '/out/bin/AA10ZoneGoLifecycleProbe/release/AA10ZoneGoLifecycleProbe.dll'))
    $stages.Add('production-csharp-concurrent-and-reentrant-npc-disconnect')
    $sessionRoot = Join-Path $artifactRoot 'session-probe'
    New-Item -ItemType Directory -Force -Path $sessionRoot | Out-Null
    $sessionSdk = @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '512m',
        '-e', 'DOTNET_CLI_TELEMETRY_OPTOUT=1', '-e', 'DOTNET_PROCESSOR_COUNT=2',
        '-v', "${repoRoot}:/src:ro", '-v', "${sessionRoot}:/out", '-w', '/src', $sdkImage)
    Invoke-DockerChecked -DockerArguments ($sessionSdk + @('dotnet', 'build',
        'Tools/AA10ZoneGoSessionProbe/AA10ZoneGoSessionProbe.csproj', '-c', 'Release', '--artifacts-path', '/out',
        '--configfile', '/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config'))
    Invoke-DockerChecked -DockerArguments ($sessionSdk + @('dotnet',
        '/out/bin/AA10ZoneGoSessionProbe/release/AA10ZoneGoSessionProbe.dll'))
    $stages.Add('production-csharp-session-registry-concurrency-stable-snapshots-and-reentrant-predicates')
    $persistenceRoot = Join-Path $artifactRoot 'persistence'
    New-Item -ItemType Directory -Force -Path $persistenceRoot | Out-Null
    $persistenceSdk = @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '512m',
        '-e', 'DOTNET_CLI_TELEMETRY_OPTOUT=1', '-e', 'DOTNET_PROCESSOR_COUNT=2',
        '-v', "${repoRoot}:/src:ro", '-v', "${persistenceRoot}:/out", '-w', '/src', $sdkImage)
    Invoke-DockerChecked -DockerArguments ($persistenceSdk + @('dotnet', 'build',
        'Tools/AA10ZoneGoPersistenceProbe/AA10ZoneGoPersistenceProbe.csproj', '-c', 'Release', '--artifacts-path', '/out',
        '--configfile', '/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config'))
    Invoke-DockerChecked -DockerArguments ($persistenceSdk + @('dotnet',
        '/out/bin/AA10ZoneGoPersistenceProbe/release/AA10ZoneGoPersistenceProbe.dll', '/src', '/out/persistence-fixtures.json'))
    Copy-Item -LiteralPath (Join-Path $persistenceRoot 'persistence-fixtures.json') -Destination (Join-Path $moduleRoot 'internal\bootstrap\testdata\persistence-fixtures.json')
    $stages.Add('production-csharp-persistent-npc-identity-death-instance-isolation-and-201-row-wire-chunks')
    if ($WithPersistentLifecycle) {
        Invoke-DockerChecked -DockerArguments ($persistenceSdk + @('dotnet', 'build',
            'Tools/AA10ZoneGoLabInstancesProbe/AA10ZoneGoLabInstancesProbe.csproj', '-c', 'Release', '--artifacts-path', '/out',
            '--configfile', '/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config'))
        Invoke-DockerChecked -DockerArguments ($persistenceSdk + @('dotnet',
            '/out/bin/AA10ZoneGoLabInstancesProbe/release/AA10ZoneGoLabInstancesProbe.dll'))
        $stages.Add('private-world-copy-ownership-disabled-profile-concurrent-capacity-and-drained-delete-gates')
        Invoke-DockerChecked -DockerArguments ($persistenceSdk + @('dotnet', 'build',
            'Tools/AA10SkillTimelineLifetimeProbe/AA10SkillTimelineLifetimeProbe.csproj', '-c', 'Release', '--artifacts-path', '/out',
            '--configfile', '/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config'))
        Invoke-DockerChecked -DockerArguments ($persistenceSdk + @('dotnet',
            '/out/bin/AA10SkillTimelineLifetimeProbe/release/AA10SkillTimelineLifetimeProbe.dll'))
        $stages.Add('production-timeline-owner-retention-active-release-and-id-wraparound-collection')
    }
    $entityRoot = Join-Path $artifactRoot 'entities'
    New-Item -ItemType Directory -Force -Path $entityRoot | Out-Null
    $entitySdk = @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '1g',
        '-e', 'DOTNET_CLI_TELEMETRY_OPTOUT=1', '-v', "${repoRoot}:/src:ro", '-v', "${entityRoot}:/out", '-w', '/src', $sdkImage)
    Invoke-DockerChecked -DockerArguments ($entitySdk + @('dotnet', 'build',
        'Tools/AA10ZoneGoEntityFixtures/AA10ZoneGoEntityFixtures.csproj', '-c', 'Release', '--artifacts-path', '/out',
        '--configfile', '/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config'))
    Invoke-DockerChecked -DockerArguments ($entitySdk + @('dotnet',
        '/out/bin/AA10ZoneGoEntityFixtures/release/AA10ZoneGoEntityFixtures.dll', '/src', '/out/entity-fixtures.json'))
    Copy-Item -LiteralPath (Join-Path $entityRoot 'entity-fixtures.json') -Destination (Join-Path $moduleRoot 'internal\entity\testdata\entity-fixtures.json')
    $entityFixtureRoot = Join-Path $moduleRoot 'internal\entity\testdata'
    Invoke-DockerChecked -DockerArguments @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '256m',
        '-e', 'PYTHONDONTWRITEBYTECODE=1', '-v', "${PSScriptRoot}:/scripts:ro", '-v', "${entityFixtureRoot}:/out", $pythonImage,
        'python', '/scripts/tests/generate_zonego_entity_catalog_fixture.py', '--output', '/out/content.zgpack')
    $stages.Add('production-csharp-npc-fixtures-and-synthetic-content')
    Invoke-DockerChecked -DockerArguments @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '256m',
        '-e', 'PYTHONDONTWRITEBYTECODE=1', '-v', "${PSScriptRoot}:/scripts:ro", '-v', "${entityFixtureRoot}:/out", $pythonImage,
        'python', '/scripts/tests/generate_zonego_population_fixture.py', '--output', '/out/population.zgpack')
    $stages.Add('synthetic-population-activation-fixture')
    Invoke-DockerChecked -DockerArguments @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '256m',
        '-e', 'PYTHONDONTWRITEBYTECODE=1', '-v', "${PSScriptRoot}:/scripts:ro", '-v', "${entityFixtureRoot}:/out", $pythonImage,
        'python', '/scripts/tests/generate_zonego_birth_fixture.py', '--output', '/out/birth.zgpack')
    $stages.Add('synthetic-groups-weighted-birth-and-area-fixture')
    $controlFixtureRoot = Join-Path $moduleRoot 'internal\control\testdata'
    New-Item -ItemType Directory -Force -Path $controlFixtureRoot | Out-Null
    Invoke-DockerChecked -DockerArguments @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '256m',
        '-e', 'PYTHONDONTWRITEBYTECODE=1', '-v', "${PSScriptRoot}:/scripts:ro", '-v', "${controlFixtureRoot}:/out", $pythonImage,
        'python', '/scripts/MakeAa10ZoneGoControlFixture.py', '/out')
    $stages.Add('synthetic-source-control-graph-orphans-seed-absence-and-gates')
    Invoke-DockerChecked -DockerArguments @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '128m',
        '-e', 'PYTHONDONTWRITEBYTECODE=1', '-v', "${PSScriptRoot}:/scripts:ro", '-v', "${entityFixtureRoot}:/out", $pythonImage,
        'python', '/scripts/tests/generate_zonego_motion_fixture.py', '--output', '/out')
    $stages.Add('synthetic-motion-model-closure-and-navigation-fixtures')
    $movementRoot = Join-Path $artifactRoot 'movement'
    New-Item -ItemType Directory -Force -Path $movementRoot | Out-Null
    $movementSdk = @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '1g',
        '-e', 'DOTNET_CLI_TELEMETRY_OPTOUT=1', '-v', "${repoRoot}:/src:ro", '-v', "${movementRoot}:/out", '-w', '/src', $sdkImage)
    Invoke-DockerChecked -DockerArguments ($movementSdk + @('dotnet', 'build',
        'Tools/AA10ZoneGoMovementFixtures/AA10ZoneGoMovementFixtures.csproj', '-c', 'Release', '--artifacts-path', '/out',
        '--configfile', '/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config'))
    Invoke-DockerChecked -DockerArguments ($movementSdk + @('dotnet',
        '/out/bin/AA10ZoneGoMovementFixtures/release/AA10ZoneGoMovementFixtures.dll', '/src', '/out/movement-fixtures.json'))
    Copy-Item -LiteralPath (Join-Path $movementRoot 'movement-fixtures.json') -Destination (Join-Path $moduleRoot 'internal\wire\testdata\movement-fixtures.json')
    $stages.Add('production-csharp-unit-movement-fixtures')
    Invoke-DockerChecked -DockerArguments @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '512m',
        '-e', 'PYTHONDONTWRITEBYTECODE=1', '-v', "${repoRoot}:/src:ro", $pythonImage, 'python',
        '-W', 'error::ResourceWarning', '-m', 'unittest', 'discover', '-s', '/src/Scripts/tests', '-p', 'test_aa10_zonego_*.py', '-v')
    $fixtureRoot = Join-Path $moduleRoot 'internal\catalog\testdata'
    Invoke-DockerChecked -DockerArguments @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '512m',
        '-e', 'PYTHONDONTWRITEBYTECODE=1', '-v', "${PSScriptRoot}:/scripts:ro", '-v', "${fixtureRoot}:/out", $pythonImage,
        'python', '/scripts/tests/generate_zonego_catalog_fixture.py', '--output', '/out/synthetic.zgpack')
    $stages.Add('python-catalog-and-native-export-tests-and-fixture')
    Invoke-DockerChecked -DockerArguments @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '256m',
        '-e', 'PYTHONDONTWRITEBYTECODE=1', '-v', "${repoRoot}:/src:ro", $pythonImage, 'python',
        '-m', 'unittest', 'discover', '-s', '/src/Scripts/tests', '-p', 'test_aa10_initial_game_schema.py', '-v')
    $stages.Add('fresh-schema-feature-coverage')
    Invoke-DockerChecked -DockerArguments @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '1g',
        '-e', 'GOTOOLCHAIN=local', '-e', 'GOMAXPROCS=2', '-e', 'CGO_ENABLED=0', '-e', 'GOCACHE=/cache',
        '-v', "${moduleRoot}:/src:ro", '-v', "${cacheRoot}:/cache", '-w', '/src', $goImage,
        'sh', '/src/scripts/test.sh', "$FuzzSeconds")
    $stages.Add('go-tests-vet-fuzz')
    if (-not $SkipImageBuild) {
        Invoke-DockerChecked -DockerArguments @('build', '--pull=false', '--network=none',
            '-t', $workerImage, $moduleRoot)
        $stages.Add('static-worker-image')
    }
    Invoke-DockerChecked -DockerArguments @('run', '--rm', '--pull', 'never', '--network', 'none',
        '--read-only', '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges', '--pids-limit', '64',
        '--cpus', '2', '--memory', '128m', $workerImage, '--lab-self-test', '--zones', '8', '--heartbeats', '2')
    $stages.Add('eight-session-container-smoke')
    if ($WithRetailCatalog) {
        $catalogRoot = Join-Path $artifactRoot 'catalog'
        $retailSource = Join-Path $aa10Root 'data\sqlite\authoritative\game_decrypted.sqlite3'
        if (-not (Test-Path -LiteralPath $retailSource -PathType Leaf)) { throw 'Authoritative SQLite missing.' }
        New-Item -ItemType Directory -Force -Path $catalogRoot | Out-Null
        $compilerArgs = @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '1g',
            '--label', 'aaemu.task=zonego', '-e', 'PYTHONDONTWRITEBYTECODE=1',
            '-v', "${PSScriptRoot}:/scripts:ro", '-v', "${retailSource}:/input/game_decrypted.sqlite3:ro",
            '-v', "${catalogRoot}:/out", $pythonImage, 'python', '/scripts/BuildAa10ZoneGoCatalog.py',
            '--source', '/input/game_decrypted.sqlite3', '--output', '/out/catalog.zgpack', '--manifest', '/out/catalog.manifest.json')
        Invoke-DockerChecked -DockerArguments $compilerArgs
        $firstCatalog = Get-Content -Raw -LiteralPath (Join-Path $catalogRoot 'catalog.manifest.json') | ConvertFrom-Json
        Invoke-DockerChecked -DockerArguments $compilerArgs
        $secondCatalog = Get-Content -Raw -LiteralPath (Join-Path $catalogRoot 'catalog.manifest.json') | ConvertFrom-Json
        if ($firstCatalog.output.sha256 -ne $secondCatalog.output.sha256 -or $firstCatalog.source.sha256 -ne $secondCatalog.source.sha256) {
            throw 'Non-deterministic catalog or source changed.'
        }
        if ($secondCatalog.source.sha256 -ne '87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f') {
            throw 'Retail source identity changed; review before accepting the projection.'
        }
        $stages.Add('partial-retail-catalog-two-identical-builds')
        Invoke-DockerChecked -DockerArguments @('build', '--pull=false', '--network=none', '--target', 'catalog-inspector',
            '-t', 'aaemu10-zonego:catalog-lab', $moduleRoot)
        & docker run --rm --pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges `
            --pids-limit 64 --cpus 2 --memory 128m -v "${catalogRoot}:/data:ro" aaemu10-zonego:catalog-lab `
            --inspect /data/catalog.zgpack --sha256 $secondCatalog.output.sha256 --logical-contexts 16 |
            Set-Content -LiteralPath (Join-Path $catalogRoot 'probe.json') -Encoding utf8
        if ($LASTEXITCODE -ne 0) { throw 'Non-root catalog inspector failed.' }
        Invoke-DockerChecked -DockerArguments @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '512m',
            '-e', 'PYTHONDONTWRITEBYTECODE=1', '-v', "${PSScriptRoot}:/scripts:ro",
            '-v', "${retailSource}:/input/game_decrypted.sqlite3:ro", '-v', "${catalogRoot}:/out:ro", $pythonImage,
            'python', '/scripts/VerifyAa10ZoneGoCatalog.py', '--source', '/input/game_decrypted.sqlite3', '--probe', '/out/probe.json')
        $stages.Add('non-root-shared-catalog-and-sqlite-samples')
    }
    if ($WithRetailGeometry) {
        $geometryRoot = Join-Path $artifactRoot 'geometry'
        $geometrySource = Join-Path $aa10Root 'forensics\output\aa10-client-forensics\sandbox-zone-separate-20261029\assets\donor-ga\worlds\instance_training_camp_1on1_ga\zone\406\netmission0.bai'
        if (-not (Test-Path -LiteralPath $geometrySource -PathType Leaf)) { throw 'Existing donor geometry extraction missing; no automatic full-client copy.' }
        New-Item -ItemType Directory -Force -Path $geometryRoot | Out-Null
        $geometrySdk = @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '1g',
            '-e', 'DOTNET_CLI_TELEMETRY_OPTOUT=1', '-v', "${repoRoot}:/src:ro", '-v', "${geometryRoot}:/out", '-w', '/src', $sdkImage)
        Invoke-DockerChecked -DockerArguments ($geometrySdk + @('dotnet', 'build',
            'Tools/AA10ZoneGoGeometryProbe/AA10ZoneGoGeometryProbe.csproj', '-c', 'Release', '--artifacts-path', '/out',
            '--configfile', '/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config'))
        Invoke-DockerChecked -DockerArguments @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '512m',
            '-v', "${geometryRoot}:/out", '-v', "${geometrySource}:/data/netmission0.bai:ro", $sdkImage, 'dotnet',
            '/out/bin/AA10ZoneGoGeometryProbe/release/AA10ZoneGoGeometryProbe.dll', '/data/netmission0.bai', '/out/csharp-probe.json')
        Invoke-DockerChecked -DockerArguments @('build', '--pull=false', '--network=none', '--target', 'geometry-inspector',
            '-t', 'aaemu10-zonego:geometry-lab', $moduleRoot)
        & docker run --rm --pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges `
            --pids-limit 64 --cpus 2 --memory 64m -v "${geometrySource}:/data/netmission0.bai:ro" aaemu10-zonego:geometry-lab `
            --netmission /data/netmission0.bai --sha256 d3f4b7870fe1d8ae8b6fd5fe3fcd3a029d1d768f278e94a51b476c589e0d181d |
            Set-Content -LiteralPath (Join-Path $geometryRoot 'go-probe.json') -Encoding utf8
        if ($LASTEXITCODE -ne 0) { throw 'Non-root geometry inspector failed.' }
        Invoke-DockerChecked -DockerArguments @('run', '--rm', '--pull', 'never', '--network', 'none', '--cpus', '2', '--memory', '128m',
            '-e', 'PYTHONDONTWRITEBYTECODE=1', '-v', "${PSScriptRoot}:/scripts:ro", '-v', "${geometryRoot}:/out:ro", $pythonImage,
            'python', '/scripts/VerifyAa10ZoneGoGeometry.py', '--go-probe', '/out/go-probe.json', '--csharp-probe', '/out/csharp-probe.json')
        $stages.Add('csharp-go-netmission-complete-projection')
    }
    if ($WithRetailTerrain) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoTerrainProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Retail terrain proof failed.' }
        $stages.Add('csharp-go-original-heightmap-samples-and-source-surface')
    }
    if ($WithRetailNavigation) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoNavigationProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Retail navigation proof failed.' }
        $stages.Add('csharp-go-vertices-and-bounded-retail-triangle-routes')
    }
    if ($WithRetailAreas) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoAreaProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Retail area projection proof failed' }
        $stages.Add('native-layout-python-csharp-go-complete-four-section-area-projection')
    }
    if ($WithWorldIntegration) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoSessionProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Private World concurrent transport sessions proof failed.' }
        $stages.Add('real-world-simultaneous-tcp-accept-close-callbacks-without-restart')
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoWorldProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Private World integration proof failed.' }
        $stages.Add('real-private-world-two-zones-bootstrap-heartbeats-clean-disconnect')
    }
    if ($WithNpcIntegration) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoNpcProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Private World NPC integration proof failed.' }
        $stages.Add('real-ambient-npcs-two-zones-shared-catalog-explicit-retirement')
    }
    if ($WithNpcMotion) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoNpcProof.py') --with-motion
        if ($LASTEXITCODE -ne 0) { throw 'Private World movement observation proof failed.' }
        $stages.Add('world-observed-npc-displacement-stop-and-no-orphan-mirrors')
    }
    if ($WithNpcPath) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoPathProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Retail path, terrain and World observation proof failed.' }
        $stages.Add('retail-geometry-model-closure-terrain-and-world-observed-npc-paths')
    }
    if ($WithNpcPopulation) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoPopulationProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Retail population and World observation proof failed.' }
        $stages.Add('all-source-placements-ordinary-population-world-poses-rejections-and-cleanup')
    }
    if ($WithNpcBirth) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoBirthProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Initial population, groups and World observation proof failed.' }
        $stages.Add('source-initial-population-areas-weighted-members-groups-and-world-ids')
    }
    if ($WithPersistentBootstrap) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoPersistenceWorldProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Source-bound local-world persistent bootstrap proof failed.' }
        $stages.Add('native-local-world-mode-source-xml-binding-and-exact-persistent-world-rows-in-two-go-sessions')
    }
    if ($WithPersistentLifecycle) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoPersistentLifecycleProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Real World copies, persistent actor reentry, isolation or retirement proof failed.' }
        $stages.Add('persistent-actors-real-world-copies-abrupt-disconnect-saved-identity-isolation-inactive-reentry-and-drain')
    }
    if ($WithNpcRearm) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoRearmProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Selected-slot generation and World observation proof failed.' }
        $stages.Add('selected-slot-generations-fresh-groups-unselected-world-ids-and-cleanup')
    }
    if ($WithSpawnSchedule) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoSpawnScheduleProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Source spawner scheduling offline proof failed.' }
        $stages.Add('all-source-spawner-delays-and-independent-bounded-scheduling-replay')
    }
    if ($WithSignalContracts) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoSignalProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Native spawner signal decode and offline planning proof failed.' }
        $stages.Add('native-signal-envelope-reasons-nine-branch-offline-plans-and-current-csharp-writer')
    }
    if ($WithSourceControl -or $WithControlledSource -or $WithSpawnerSignals -or $WithImmediateSignals) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoControlProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Shared source-control projection/all-scene proof failed.' }
        $stages.Add('all-main-world-scenes-independent-source-control-flags-and-three-heap-measurements')
    }
    if ($WithControlledSource) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoControlledWorldProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Private World source-controlled cold population failed.' }
        $stages.Add('live-source-controlled-cold-population-clock-withholding-and-drain')
    }
    if ($WithSpawnerSignals) {
        & python -B (Join-Path $repoRoot 'Scripts/RunAa10ZoneGoSignalWorldProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Private World spawner signal execution proof failed' }
        $stages.Add('live-world-spawner-queue-handler-and-ordinary-retirement-signal-execution')
    }
    if ($WithImmediateSignals) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoSignalWorldProof.py') --immediate
        if ($LASTEXITCODE -ne 0) { throw 'Private World immediate spawner signal proof failed' }
        $stages.Add('live-world-immediate-spawner-budgets-contexts-replacement-and-one-shot-control')
    }
    if ($WithNpcContext) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoContextProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Private World spawn context transport proof failed.' }
        $stages.Add('thirty-creator-reason-context-roundtrips-observed-world-actors-and-cleanup')
    }
    if ($WithSpawnerTime) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoTimeProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Source spawner time predicate proof failed.' }
        $stages.Add('all-source-spawner-time-predicates-offline-no-gameplay-acceptance')
    }
    if ($WithSourceLifecycle) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoLifecycleProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Live source scheduling and shared slot pool proof failed.' }
        $stages.Add('live-source-scheduling-dynamic-occupancy-slots-world-ids-and-drain')
    }
    if ($WithWorldClock) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoClockProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'World clock independent TCP capture proof failed.' }
        $stages.Add('world-authoritative-clock-two-zones-independent-tcp-capture')
    }
    if ($WithTemporalLifecycle) {
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoScheduledClockProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Actual World clock and enabled schedule gate proof failed.' }
        $stages.Add('actual-world-clock-source-population-normal-schedule-gate-and-drain')
        & python -B (Join-Path $PSScriptRoot 'RunAa10ZoneGoTemporalProof.py')
        if ($LASTEXITCODE -ne 0) { throw 'Controlled clock source lifecycle proof or private gate restoration failed.' }
        $stages.Add('controlled-clock-source-lifecycles-real-world-and-private-gate-restoration')
    }
    $succeeded = $true
}
finally {
    Pop-Location
    $freeAfter = (Get-PSDrive -Name $taskDrive).Free
    $manifest = [ordered]@{
        schema_version = 1; started_at_utc = $startedAt; finished_at_utc = [DateTime]::UtcNow.ToString('o')
        succeeded = $succeeded; stages_passed = @($stages.ToArray()); go_image = $goImage; sdk_image = $sdkImage
        worker_image = $workerImage; python_image = $pythonImage; free_before_bytes = $freeBefore; free_after_bytes = $freeAfter
        profile = 'transport-lab-v1'; native_parity = $false; gameplay_implemented = $false
        with_partial_retail_catalog = [bool]$WithRetailCatalog
        with_retail_geometry = [bool]$WithRetailGeometry
        with_retail_terrain = [bool]$WithRetailTerrain
        with_retail_navigation = [bool]$WithRetailNavigation
        with_retail_areas = [bool]$WithRetailAreas
        with_private_world_integration = [bool]$WithWorldIntegration
        with_persistent_world_bootstrap = [bool]$WithPersistentBootstrap
        with_persistent_actor_lifecycle = [bool]$WithPersistentLifecycle
        with_real_npc_integration = [bool]$WithNpcIntegration
        with_observed_npc_motion = [bool]$WithNpcMotion
        with_observed_npc_path = [bool]$WithNpcPath
        with_source_npc_population = [bool]$WithNpcPopulation
        with_source_initial_birth = [bool]$WithNpcBirth
        with_selected_slot_rearm = [bool]$WithNpcRearm
        with_offline_spawn_scheduling = [bool]$WithSpawnSchedule
        with_live_source_lifecycle = [bool]$WithSourceLifecycle
        with_controlled_temporal_lifecycle = [bool]$WithTemporalLifecycle
        with_offline_signal_contracts = [bool]$WithSignalContracts
        with_spawn_context_roundtrips = [bool]$WithNpcContext
        with_shared_source_control = [bool]($WithSourceControl -or $WithControlledSource -or $WithSpawnerSignals -or $WithImmediateSignals)
        with_controlled_source_cold_population = [bool]$WithControlledSource
        with_spawner_signal_execution = [bool]$WithSpawnerSignals
        with_immediate_spawner_signal_execution = [bool]$WithImmediateSignals
        with_offline_spawner_time_predicates = [bool]$WithSpawnerTime
        with_world_clock_and_independent_capture = [bool]$WithWorldClock
        copied_full_clients_or_databases = 0; changed_existing_service_lifecycle = $false
        restarted_private_world_for_controlled_clock = [bool]$WithTemporalLifecycle
    }
    $manifest | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $manifestPath -Encoding utf8
    Write-Host "Validation manifest: $manifestPath"
}
