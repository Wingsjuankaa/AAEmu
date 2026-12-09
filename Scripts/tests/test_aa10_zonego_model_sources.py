"""Native file-open identity/lookup separation and atomic source-index gates."""
import hashlib
import importlib.util
from pathlib import Path
import tempfile
import unittest
SPEC=importlib.util.spec_from_file_location("model_sources",Path(__file__).resolve().parents[1]/"ResolveAa10ZoneGoModelSources.py")
source=importlib.util.module_from_spec(SPEC);SPEC.loader.exec_module(source)

class ModelSources(unittest.TestCase):
 def resolve(self,keys,rows,sha=None):
  raw=("name\tsize\toffset\tmd5\n"+"".join(n+"\t10\t100\t"+"a"*32+"\n" for n in rows)).encode()
  with tempfile.TemporaryDirectory() as temp:
   index=Path(temp)/"index.tsv";index.write_bytes(raw)
   return source.resolve_sources(keys,index,sha or hashlib.sha256(raw).hexdigest())
 def test_native_open_lookup_keeps_archived_identity(self):
  raw="game/objects/Archive/A.cgf "
  result=self.resolve([raw,"game/objects/archive/a.cgf"],["game/objects/archive/a.cgf"])
  self.assertTrue(result["all_model_sources_resolved"])
  self.assertEqual(result["models"][0]["key"],raw)
  self.assertEqual(result["models"][0]["lookup_key"],"game/objects/archive/a.cgf")
  self.assertEqual(len(result["models"]),2)
  self.assertFalse(result["physical_geometry_or_NoGeometry_accepted"])
 def test_missing_asset_does_not_become_no_geometry(self):
  result=self.resolve(["game/missing.cgf "],[])
  self.assertFalse(result["all_model_sources_resolved"])
  self.assertEqual(result["models"][0]["status"],"missing_index_entry_unknown_default")
 def test_unqualified_names_remain_unsupported(self):
  for raw in ["", "  ","game/a.cgf\t","game/a.cgf\u00a0","game/../a.cgf","game/a\x00.cgf","game\\a.cgf"]:
   with self.assertRaises(ValueError):source.open_lookup_key(raw)
 def test_sha_and_ambiguous_index_reject(self):
  with self.assertRaises(ValueError):self.resolve(["game/a.cgf"],["game/a.cgf"],"0"*64)
  with self.assertRaises(ValueError):self.resolve(["game/a.cgf"],["game/a.cgf","game/a.cgf"])
 def test_malformed_identity_collection_rejects(self):
  for keys in [[], {}, ["game/a.cgf", "game/a.cgf"], [{}], [3]]:
   with self.assertRaises(ValueError):self.resolve(keys,[])
 def test_internal_and_leading_spaces_not_erased(self):
  self.assertEqual(source.open_lookup_key(" game/some model.cgf  ")," game/some model.cgf")

if __name__=="__main__":unittest.main()
