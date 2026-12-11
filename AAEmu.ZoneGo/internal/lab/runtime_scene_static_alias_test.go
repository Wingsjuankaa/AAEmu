package lab

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func TestOriginalSceneStaticAliasesVerifyBytesBeforeReusingPhysicsLab(t *testing.T) {
	c, content := originalHoldRuntimeConfigLab(t)
	cache := map[runtimeSceneStaticCacheKey]*geometry.CompiledStaticSceneLab{}
	if err := prepareRuntimeSceneGroupCached(c, content, cache); err != nil {
		t.Fatal(err)
	}
	first := c.sceneEnvironment
	data, err := os.ReadFile(c.Scene.StaticSource.Path)
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias.json")
	if err = os.WriteFile(alias, data, 0600); err != nil {
		t.Fatal(err)
	}
	clone := func() *RuntimeConfig {
		raw, e := json.Marshal(c)
		if e != nil {
			t.Fatal(e)
		}
		var other RuntimeConfig
		if e = json.Unmarshal(raw, &other); e != nil {
			t.Fatal(e)
		}
		return &other
	}
	other := clone()
	other.Scene.StaticSource.Path = alias
	if err = prepareRuntimeSceneGroupCached(other, content, cache); err != nil {
		t.Fatal(err)
	}
	if other.sceneEnvironment == first || other.sceneEnvironment.config == first.config || other.sceneEnvironment.scene != first.scene || len(cache) != 1 {
		t.Fatal("verified identical physical bytes duplicated or state environment shared")
	}
	bad := clone()
	bad.Scene.StaticSource.Path = filepath.Join(t.TempDir(), "corrupt.json")
	if err = os.WriteFile(bad.Scene.StaticSource.Path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = prepareRuntimeSceneGroupCached(bad, content, cache); err == nil || bad.sceneEnvironment != nil || len(cache) != 1 {
		t.Fatal("corrupt alias acquired cached physical clearance")
	}
	missing := clone()
	missing.Scene.StaticSource.Path = alias + "missing"
	if prepareRuntimeSceneGroupCached(missing, content, cache) == nil || missing.sceneEnvironment != nil || len(cache) != 1 {
		t.Fatal("missing alias acquired clearance")
	}
	// Scope/query profile participates in the key, even with identical bytes.
	changed := clone()
	changed.Scene.StaticSpec.QueryEntityMask++
	if e := prepareRuntimeSceneGroupCached(changed, content, cache); e == nil && changed.sceneEnvironment.scene == first.scene {
		t.Fatal("different physical query scope reused another scene")
	}
}
