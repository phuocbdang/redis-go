package data_structure

import (
	"math"

	"github.com/spaolacci/murmur3"
)

/*
 *Log10PointFive is a precomputed for log10(0.5)
 */
const Log10PointFive = -0.30102999566

type CMS struct {
	width   uint32
	depth   uint32
	counter [][]uint32
}

func CreateCMS(w uint32, d uint32) *CMS {
	cms := &CMS{
		width: w,
		depth: d,
	}
	cms.counter = make([][]uint32, d)
	for i := uint32(0); i < d; i++ {
		cms.counter[i] = make([]uint32, w)
	}
	return cms
}

func CalcCMSDim(errRate float64, probability float64) (uint32, uint32) {
	/*
	* CalcCMSDim calculates the dimensions (width and depth) of the CMS
	* based on the desired error rate and probability of accuracy.
	* It uses mathematical formulas to determine the optimal size of the
	* underlying data structure to balance memory usage and accuracy.
	*
	* Parameters:
	* - errRate: The acceptable error rate (epsilon) for the count estimates.
	* - probability: The desired probability (delta) that the estimates are within the error bounds.
	*
	* Returns:
	* - width (w): The number of columns in the CMS, which affects the accuracy of the estimates.
	* - depth (d): The number of rows in the CMS, which affects the probability of accuracy.
	*
	* Formulas:
	* - width (w) = ceil(2 / errRate)
	* - depth (d) = ceil(log10(probability) / log10(0.5))
	*
	* These formulas ensure that the CMS provides estimates with the specified error rate
	* and confidence level while optimizing memory usage.
	 */
	w := uint32(math.Ceil(2.0 / errRate))
	d := uint32(math.Ceil(math.Log10(probability) / Log10PointFive))
	return w, d
}

func (c *CMS) calcHash(item string, seed uint32) uint32 {
	hasher := murmur3.New32WithSeed(seed)
	hasher.Write([]byte(item))
	return hasher.Sum32()
}

func (c *CMS) IncrBy(item string, value uint32) uint32 {
	var minCount uint32 = math.MaxUint32
	for i := uint32(0); i < c.depth; i++ {
		hash := c.calcHash(item, i)
		j := hash % c.width
		if math.MaxUint32-c.counter[i][j] < value {
			c.counter[i][j] = math.MaxUint32
		} else {
			c.counter[i][j] += value
		}
		minCount = min(c.counter[i][j], minCount)
	}
	return minCount
}

func (c *CMS) Count(item string) uint32 {
	var minCount uint32 = math.MaxUint32
	for i := uint32(0); i < c.depth; i++ {
		hash := c.calcHash(item, i)
		j := hash % c.width
		minCount = min(minCount, c.counter[i][j])
	}
	return minCount
}
