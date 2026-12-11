import copy
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from RunAa10ZoneGoWorldCaptureProof import validate_solo_self_area_source, validate_solo_self_area_witness
from RunAa10ZoneGoWorldCaptureProof import validate_solo_population_pair


class SelfAreaInputsTests(unittest.TestCase):
    def fixture(self):
        source = dict(owner_zone_id=179, original_self_area_birth=True,
                      spawn=dict(template_id=7648, spawner_id=4905, spawner_type=3712),
                      zone_origin=[14336, 13312], path_block=[59, 58], terrain_cell=[14, 14],
                      files=dict(definition=dict(sha256='eb1cb02b7365ca008536241e657a1e6bae42bb1dd67556bb1dae2bea34cd4904'),
                                 placements=dict(sha256='e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf')))
        witness = dict(Reports=[dict(BidirectionalStaticSeparation=True, Points=[[1, 2, 3]])],
                       SelfArea=dict(Name='4905', BorrowedOriginalVertices=True, NativeRegistrationAccepted=False,
                                     PositiveRoutes=1, OutsideNegative=dict(Decision=1, NoRoute=True, NativeRegistrationAccepted=False)))
        return source, witness

    def test_exact_area_and_source_only_witness(self):
        source, witness = self.fixture()
        self.assertTrue(validate_solo_self_area_source(source))
        validate_solo_self_area_witness(source, witness)

    def test_old_point_profile_remains_explicitly_without_self_area(self):
        source, _ = self.fixture()
        source.pop('original_self_area_birth')
        source['spawn'].update(spawner_id=26613, spawner_type=8503)
        self.assertFalse(validate_solo_self_area_source(source))
        validate_solo_self_area_witness(source, {})
        with self.assertRaises(AssertionError):
            validate_solo_self_area_witness(source, {'SelfArea': {}})

    def test_wrong_scope_flag_source_or_geometry_rejected(self):
        for mutate in [lambda s: s.update(owner_zone_id=149), lambda s: s.update(original_self_area_birth=1),
                       lambda s: s['spawn'].update(template_id=1599), lambda s: s['spawn'].update(spawner_id=4906),
                       lambda s: s['spawn'].update(spawner_type=8503), lambda s: s.pop('original_self_area_birth'),
                       lambda s: s['files']['placements'].update(sha256='0'*64),
                       lambda s: s['files']['definition'].update(sha256='0'*64),
                       lambda s: s.update(zone_origin=[0, 0]), lambda s: s.update(path_block=[61, 59]),
                       lambda s: s.update(terrain_cell=[15, 14])]:
            source, _ = self.fixture()
            mutate(source)
            with self.assertRaises(AssertionError):
                validate_solo_self_area_source(source)

    def test_missing_negative_positive_route_or_wrong_attribution_rejected(self):
        for mutate in [lambda w: w['SelfArea'].update(Name='4906'), lambda w: w['SelfArea'].update(NativeRegistrationAccepted=True),
                       lambda w: w['SelfArea'].update(PositiveRoutes=2), lambda w: w['Reports'].clear(),
                       lambda w: w['SelfArea']['OutsideNegative'].update(NoRoute=False),
                       lambda w: w['SelfArea']['OutsideNegative'].update(Decision=2),
                       lambda w: w['Reports'].append(dict(NoRoute=True, Points=[[1, 2, 3]]))]:
            source, witness = self.fixture()
            mutate(witness)
            with self.assertRaises(AssertionError):
                validate_solo_self_area_witness(source, witness)

    def population(self):
        primary,_=self.fixture()
        primary.update(schema='source-qualified-solo-roaming-scene-v1',static_spec={'pinned':'scene'})
        primary['spawn']['table_index']=24
        extra=copy.deepcopy(primary);extra.update(population_idle_only=True);extra['spawn']['table_index']=21
        cohort=[copy.deepcopy(primary['spawn']),copy.deepcopy(extra['spawn'])]
        primary['source_cohort']=copy.deepcopy(cohort);extra['source_cohort']=copy.deepcopy(cohort)
        return primary,extra

    def test_two_distinct_original_descriptors_can_share_source_spawner(self):
        self.assertTrue(validate_solo_population_pair(*self.population()))

    def test_complete_five_birth_cohort_preserves_primary_and_last_source(self):
        primary,extra=self.population()
        cohort=[dict(primary['spawn'],table_index=i) for i in [24,25,23,12,21]]
        primary['source_cohort']=copy.deepcopy(cohort);extra['source_cohort']=copy.deepcopy(cohort)
        self.assertTrue(validate_solo_population_pair(primary,extra))
        for change in [lambda e:e['source_cohort'].pop(2),lambda e:e['source_cohort'][2].update(table_index=25),
                       lambda e:e['spawn'].update(table_index=12)]:
            bad=copy.deepcopy(extra);change(bad)
            with self.assertRaises((AssertionError,KeyError)):validate_solo_population_pair(primary,bad)

    def test_missing_or_changed_source_cohort_cannot_borrow_area_permission(self):
        for mutate in [lambda e:e.pop('source_cohort'),lambda e:e['source_cohort'].reverse(),
                       lambda e:e['source_cohort'].append(copy.deepcopy(e['spawn'])),
                       lambda e:e['spawn'].update(table_index=24),lambda e:e['files']['placements'].update(sha256='0'*64),
                       lambda e:e.update(original_self_area_birth=False),lambda e:e['static_spec'].update(pinned='different')]:
            primary,extra=self.population();mutate(extra)
            with self.assertRaises((AssertionError,KeyError)):
                validate_solo_population_pair(primary,extra)

    def test_witness_must_match_its_actual_prepared_cohort(self):
        source,witness=self.fixture();source['source_cohort']=[copy.deepcopy(source['spawn'])]
        witness.update(SourceCohort=copy.deepcopy(source['source_cohort']),SourceCohortPrepared=True,SourceCohortSharedAreaBindings=1,SourceCohortActualActors=0)
        validate_solo_self_area_witness(source,witness)
        witness['SourceCohortActualActors']=2
        with self.assertRaises(AssertionError):validate_solo_self_area_witness(source,witness)


if __name__ == '__main__':
    unittest.main()
