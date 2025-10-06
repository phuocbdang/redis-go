package core

import (
	"errors"
	"fmt"
	"redisgo/internal/constant"
	"redisgo/internal/data_structure"
	"strconv"
)

func (w *Worker) cmdBFRESERVE(args []string) []byte {
	if !(len(args) == 3 || len(args) == 5) {
		return Encode(errors.New("(error) ERR wrong number of arguments for 'BF.RESERVE' command"), false)
	}
	key := args[0]
	errRate, err := strconv.ParseFloat(args[1], 64)
	if err != nil {
		return Encode(fmt.Errorf("error rate must be a floating point number %s", args[1]), false)
	}
	capacity, err := strconv.ParseUint(args[2], 10, 64)
	if err != nil {
		return Encode(fmt.Errorf("capacity must be an integer number %s", args[2]), false)

	}
	_, exist := w.bloomStore[key]
	if exist {
		return Encode(fmt.Errorf("Bloom filter with key '%s' already exist", key), false)
	}
	w.bloomStore[key] = data_structure.CreateBloomFilter(capacity, errRate)
	return constant.RespOk
}

func (w *Worker) cmdBFMADD(args []string) []byte {
	if len(args) < 2 {
		return Encode(errors.New("(error) ERR wrong number of arguments 'BF.MADD' command"), false)
	}
	key := args[0]
	bloom, exist := w.bloomStore[key]
	if !exist {
		bloom = data_structure.CreateBloomFilter(
			data_structure.BfDefaultInitCapacity,
			data_structure.BfDefaultErrRate,
		)
		w.bloomStore[key] = bloom
	}
	var res []int
	for i := 1; i < len(args); i++ {
		item := args[i]
		added := bloom.Add(item)
		res = append(res, added)
	}
	return Encode(res, false)
}

func (w *Worker) cmdBFEXISTS(args []string) []byte {
	if len(args) != 2 {
		return Encode(errors.New("(error) ERR wrong number of arguments for 'BF.EXISTS' command"), false)
	}
	key, item := args[0], args[1]
	bloom, exist := w.bloomStore[key]
	if !exist {
		return constant.RespZero
	}
	if !bloom.Exist(item) {
		return constant.RespZero
	}
	return constant.RespOne
}
