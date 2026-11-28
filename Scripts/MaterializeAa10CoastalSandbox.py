"""Build exact independent client and Native packages from a rehearsed coastal plan."""
from __future__ import annotations

import argparse
import hashlib
import os
from pathlib import Path
import shutil

import Aa10SandboxZonePak as packages
import BuildAa10CoastalSandbox as coast
import aa10_sandbox as sandbox
import aa10_sandbox_scenarios as scenes
import aa10_sandbox_zone as prior


COPY_BLOCK = 8*1024**2
PROGRESS_STEP = 5*1024**3


def write_package(source, candidate, frozen):
    prefix = frozen['suffix_offset']
    with source.open('rb', buffering=0) as original, candidate.open('xb', buffering=0) as dest:
        accumulator = hashlib.sha256()
        remaining = prefix
        threshold = PROGRESS_STEP
        while remaining:
            block = original.read(min(COPY_BLOCK, remaining))
            if not block or dest.write(block) != len(block):
                raise OSError('The package prefix ended early or could not be copied')
            accumulator.update(block)
            remaining -= len(block)
            copied = prefix-remaining
            if copied >= threshold:
                print(f'{candidate.stem}: {copied//1024**3} GiB copiados', flush=True)
                threshold += PROGRESS_STEP
        original_hash, final_hash = accumulator, accumulator.copy()
        while block := original.read(COPY_BLOCK):
            original_hash.update(block)
        if original_hash.hexdigest().upper() != frozen['package_before']['sha256']:
            raise ValueError('The complete original package differs from the reviewed source')
        with Path(frozen['suffix_after']['path']).open('rb') as suffix:
            while block := suffix.read(COPY_BLOCK):
                if dest.write(block) != len(block):
                    raise OSError('The frozen suffix was not fully written')
                final_hash.update(block)
        dest.flush()
        os.fsync(dest.fileno())
    if candidate.stat().st_size != frozen['package_after']['size'] or candidate.stat().st_nlink != 1:
        raise ValueError('Materialization did not create a separate physical package of the planned size')
    if not packages._matches_stat(packages._stat(source), frozen['package_before']):
        raise ValueError('The original package changed while it was being copied')
    sha = final_hash.hexdigest().upper()
    print(f'{candidate.stem}: comprobando lectura completa del paquete independiente', flush=True)
    if prior.digest(candidate) != sha:
        raise ValueError('The candidate package failed the complete reread')
    return {'path': str(candidate), 'sha256': sha, **packages._stat(candidate)}


def materialize(path, expected_sha):
    path = Path(path).resolve()
    if not path.is_relative_to((sandbox.PROJECT/'artifacts/sandbox').resolve()):
        raise ValueError('Materialization requires a staged sandbox release on E')
    expected_sha = packages._digest(expected_sha)
    prior.ensure_hash(path, expected_sha)
    plan = sandbox.read_jsonc(path)
    proof = sandbox.read_jsonc(path.with_name('verification.json'))
    if (plan['patch_id'] != coast.PATCH_ID or plan['state'] != 'staged' or
            proof['deploymentSha256'] != expected_sha or
            set(plan['packages']) != {'client', 'native'}):
        raise ValueError('The exact client and Native release must pass the coastal rehearsal')
    root = sandbox.DEFAULT_ROOT
    sandbox.verify_runtime_binding(root)
    sandbox.validate_client(root)
    if scenes.selected(root)['zoneKey'] != 411:
        raise ValueError('The source must be the private Zone411 rollback base')
    directory = path.parent/'physical-candidates'
    directory.mkdir(exist_ok=False)
    result = {'deploymentSha256': expected_sha, 'packages': {}}
    for role, target in [('client', root/'client/game_pak'), ('native', root/'zone/game_pak')]:
        record = plan['packages'][role]
        _, source, frozen = packages._load_manifest(record['manifest'], record['sha256'], read_only=True)
        if source != target.resolve() or not packages._matches_stat(
                packages._stat(source), frozen['package_before']):
            raise ValueError('The frozen source is not the exact installed private package')
        if shutil.disk_usage(directory).free <= frozen['package_after']['size']:
            raise OSError('Insufficient space on E for the independent package')
        print(f'{role}: preparando {frozen["package_after"]["size"]//1024**3} GiB', flush=True)
        identity = write_package(source, directory/f'{role}.pak', frozen)
        result['packages'][role] = {'candidate': identity, 'source': frozen['package_before']}
        sandbox.write_json(directory/'verified-packages.json', result)
        print(f'{role}: paquete y SHA-256 completos verificados', flush=True)
    return directory/'verified-packages.json'


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--plan', required=True, type=Path)
    parser.add_argument('--sha256', required=True)
    args = parser.parse_args()
    print(materialize(args.plan, args.sha256))
