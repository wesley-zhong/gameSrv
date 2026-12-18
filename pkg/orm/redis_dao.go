package orm

import (
	"context"
	"encoding/json"
	"time"

	"gameSrv/pkg/log"

	"github.com/redis/go-redis/v9"
)

// RedisCasDO redis侧带版本号的缓存对象,对应Java侧 RedisCasDO
// json标签与Java序列化保持一致(v字段),供lua脚本做CAS比对
type RedisCasDO struct {
	V int64 `json:"v"`
}

// redis lua脚本,与Java侧 RedisFactory.CAS_SET_LUA/CAS_SETEX_LUA 逐句对应:
// key不存在时直接写入并返回1;存在则解析json比较v字段,等于传入版本号-1时写入(乐观锁)
//go:redis.NewScript 会按脚本内容计算sha并自动处理EVALSHA/EVAL回退,无需像Java侧手动scriptLoad
const redisCasSetLua = `local strDataObj = redis.call('get',KEYS[1]);
if(strDataObj == false) then
    redis.call('set',KEYS[1],ARGV[2])
    return 1
end
local dataObj = cjson.decode(strDataObj);
if(dataObj.v == (ARGV[1] - 1)) then
    redis.call('set',KEYS[1],ARGV[2])
    return 1
else
    return 0
end`

const redisCasSetexLua = `local strDataObj = redis.call('get',KEYS[1]);
if(strDataObj == false) then
    redis.call('set',KEYS[1],ARGV[2])
    return 1
end
local dataObj = cjson.decode(strDataObj);
if(dataObj.v == (ARGV[1] - 1)) then
    redis.call('setex',KEYS[1],ARGV[3],ARGV[2])
    return 1
else
    return 0
end`

type RedisDAO[T any] struct {
	Rdb *redis.Client
}

func (dao *RedisDAO[T]) GetByKey(key string) *T {
	ctx := context.Background()
	result, err := dao.Rdb.Get(ctx, key).Bytes()
	if err != nil {
		return nil
	}

	obj := new(T)
	if err := json.Unmarshal(result, obj); err != nil {
		return nil
	}
	return obj
}

func (dao *RedisDAO[T]) SetByKey(key string, obj *T) error {
	ctx := context.Background()
	strBody, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	return dao.Rdb.Set(ctx, key, strBody, 0).Err()
}

func (dao *RedisDAO[T]) SetWithTTL(key string, obj *T, ttl time.Duration) error {
	ctx := context.Background()
	data, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	return dao.Rdb.Set(ctx, key, data, ttl).Err()
}

// SetCas 带版本号的CAS写入,对应Java侧 RedisDAO.setCas:
// value.V会先自增1,然后仅当redis中旧值不存在或旧值.v == value.V-1时写入
// 返回true表示写入成功,false表示版本冲突(数据已被其他写入者更新)
// 用法: 读取时拿到value.V,修改业务字段后直接调SetCas,无需手动管理版本号
func (dao *RedisDAO[T]) SetCas(key string, value *RedisCasDO) bool {
	//与Java侧一致: 无论写入是否成功,调用方的版本号都已推进
	value.V++
	if dao.Rdb == nil {
		return false
	}
	strValue, err := json.Marshal(value)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	ret, err := redis.NewScript(redisCasSetLua).Run(ctx, dao.Rdb, []string{key}, value.V, string(strValue)).Int()
	if err != nil {
		log.Errorf("redis SetCas failed, key=%s err=%v", key, err)
		return false
	}
	return ret == 1
}

// SetexCas 带版本号和过期时间的CAS写入,对应Java侧 RedisDAO.setexCas
// 语义同SetCas,写入成功后key在ttl后过期
func (dao *RedisDAO[T]) SetexCas(key string, value *RedisCasDO, ttl time.Duration) bool {
	//与Java侧一致: 无论写入是否成功,调用方的版本号都已推进
	value.V++
	if dao.Rdb == nil {
		return false
	}
	strValue, err := json.Marshal(value)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	ret, err := redis.NewScript(redisCasSetexLua).Run(ctx, dao.Rdb, []string{key},
		value.V, string(strValue), int(ttl.Seconds())).Int()
	if err != nil {
		log.Errorf("redis SetexCas failed, key=%s err=%v", key, err)
		return false
	}
	return ret == 1
}

func (dao *RedisDAO[T]) Incr(key string) (int64, error) {
	ctx := context.Background()
	return dao.Rdb.Incr(ctx, key).Result()
}

func (dao *RedisDAO[T]) Del(key string) error {
	ctx := context.Background()
	return dao.Rdb.Del(ctx, key).Err()
}
