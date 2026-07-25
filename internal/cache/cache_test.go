package cache

import (
	"testing"
	"time"
)

func TestBuildKey(t *testing.T) {
	c := &PredictorCache{ttl: 10 * time.Minute}

	key1 := c.buildKey("model-a", []byte("hello"))
	key2 := c.buildKey("model-a", []byte("hello"))
	key3 := c.buildKey("model-a", []byte("world"))
	key4 := c.buildKey("model-b", []byte("hello"))

	if key1 != key2 {
		t.Errorf("same input should produce same key: %s != %s", key1, key2)
	}
	if key1 == key3 {
		t.Error("different data should produce different keys")
	}
	if key1 == key4 {
		t.Error("different model should produce different keys")
	}
}

func TestNewPredictorCache_NoRedis(t *testing.T) {
	_, err := NewPredictorCache("localhost:1", "", 0, 10*time.Minute)
	if err == nil {
		t.Fatal("expected error connecting to non-existent redis")
	}
}
