package core

import (
	"bytes"
	"errors"
	"fmt"
	"redisgo/internal/constant"
	"redisgo/internal/data_structure"
	"strconv"
	"time"
)

func (w *Worker) cmdSET(args []string) []byte {
	if len(args) < 2 || len(args) == 3 || len(args) > 4 {
		return Encode(errors.New("(error) ERR wrong number of arguments for 'SET' command"), false)
	}

	key, value := args[0], args[1]
	var ttlMs int64 = -1
	if len(args) > 2 {
		ttlSec, err := strconv.ParseInt(args[3], 10, 64)
		if err != nil {
			return Encode(errors.New("(error) ERR value is not an integer or out of range"), false)
		}
		ttlMs = ttlSec * 1000
	}
	w.dictStore.Set(key, w.dictStore.NewObj(key, value, ttlMs))
	return constant.RespOk
}

func (w *Worker) cmdGET(args []string) []byte {
	if len(args) != 1 {
		return Encode(errors.New("(error) ERR wrong number of arguments for 'GET' command"), false)
	}

	key := args[0]
	obj := w.dictStore.Get(key)
	if obj == nil {
		return constant.RespNil
	}
	if w.dictStore.HasExpired(key) {
		return constant.RespNil
	}
	return Encode(obj.Value, false)
}

func (w *Worker) cmdTTL(args []string) []byte {
	if len(args) != 1 {
		return Encode(errors.New("(error) ERR wrong number of arguments for 'TTL' command"), false)
	}

	key := args[0]
	obj := w.dictStore.Get(key)
	if obj == nil {
		return constant.TtlKeyNotExist
	}

	exp, isExpirySet := w.dictStore.GetExpiry(key)
	if !isExpirySet {
		return constant.TtlKeyExistNoExpire
	}

	remainMs := int64(exp) - time.Now().UnixMilli()
	if remainMs < 0 {
		return constant.TtlKeyNotExist
	}

	return Encode(int64(remainMs/1000), false)
}

func (w *Worker) cmdINFO(args []string) []byte {
	var info []byte
	buf := bytes.NewBuffer(info)
	buf.WriteString("# Keyspace\r\n")
	buf.WriteString(fmt.Sprintf(
		"db0:keys=%d,expires=%d,avg_ttl=%d\r\n",
		data_structure.HashKeySpaceStat.Key,
		data_structure.HashKeySpaceStat.Expire,
		w.dictStore.GetAvgTtl(),
	))
	return Encode(buf.String(), false)
}
