package orm

import (
	"testing"
)

// TestSetCas_VersionIncrement SetCas每次调用版本号自增
func TestSetCas_VersionIncrement(t *testing.T) {
	dao := &RedisDAO[int]{}
	value := &RedisCasDO{V: 5}

	//Rdb为nil时直接返回false,但版本号仍会自增(与Java侧一致: 先addVer再调用)
	if dao.SetCas("k", value) {
		t.Fatalf("SetCas with nil Rdb should return false")
	}
	if value.V != 6 {
		t.Fatalf("expected V incremented to 6, got %d", value.V)
	}

	if dao.SetexCas("k", value, 0) {
		t.Fatalf("SetexCas with nil Rdb should return false")
	}
	if value.V != 7 {
		t.Fatalf("expected V incremented to 7, got %d", value.V)
	}
}

// TestRedisCasDOJsonFormat 序列化格式需与lua脚本兼容: v字段为顶层小写
func TestRedisCasDOJsonFormat(t *testing.T) {
	dao := &RedisDAO[RedisCasDO]{}

	//复用jsonMarshal验证序列化
	s, err := jsonMarshal(&RedisCasDO{V: 42})
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if s != `{"v":42}` {
		t.Fatalf(`expected {"v":42}, got %s`, s)
	}
	_ = dao
}
