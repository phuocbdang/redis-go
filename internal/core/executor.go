package core

func (w *Worker) ExecuteAndResponse(task *Task) {
	var res []byte
	switch task.Command.Cmd {
	case "PING":
		res = w.cmdPING(task.Command.Args)
	/*
	 * Dict
	 */
	case "SET":
		res = w.cmdSET(task.Command.Args)
	case "GET":
		res = w.cmdGET(task.Command.Args)
	case "TTL":
		res = w.cmdTTL(task.Command.Args)
	case "INFO":
		res = w.cmdINFO(task.Command.Args)
	/*
	 * Set
	 */
	case "SADD":
		res = w.cmdSADD(task.Command.Args)
	case "SREM":
		res = w.cmdSREM(task.Command.Args)
	case "SMEMBERS":
		res = w.cmdSMEMBERS(task.Command.Args)
	case "SISMEMBER":
		res = w.cmdSISMEMBER(task.Command.Args)
	/*
	 * Sorted Set
	 */
	case "ZADD":
		res = w.cmdZADD(task.Command.Args)
	case "ZSCORE":
		res = w.cmdZSCORE(task.Command.Args)
	case "ZRANK":
		res = w.cmdZRANK(task.Command.Args)
	/*
	 * Count-min Sketch
	 */
	case "CMS.INITBYDIM":
		res = w.cmdCMSINITBYDIM(task.Command.Args)
	case "CMS.INITBYPROB":
		res = w.cmdCMSINITBYPROB(task.Command.Args)
	case "CMS.INCRBY":
		res = w.cmdCMSINCRBY(task.Command.Args)
	case "CMS.QUERY":
		res = w.cmdCMSQUERY(task.Command.Args)
	/*
	 * Bloom filter
	 */
	case "BF.RESERVE":
		res = w.cmdBFRESERVE(task.Command.Args)
	case "BF.MADD":
		res = w.cmdBFMADD(task.Command.Args)
	case "BF.EXISTS":
		res = w.cmdBFEXISTS(task.Command.Args)
	/*
	 * Default case
	 */
	default:
		res = []byte("-CMD NOT FOUND\r\n")
	}
	task.ReplyChan <- res
}
