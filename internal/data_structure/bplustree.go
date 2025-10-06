/*
Balanced Tree: leaf nodes have same height
Each node has M-1 keys, M children
Keys in each node are sorted
*/

package data_structure

type Item struct {
	Score  float64
	Member string
}

func (i *Item) CompareTo(other *Item) int {
	/*
	 * CompareTo compares two items based on their score and member
	 * Returns -1 if i < other, 1 if i > other, 0 if equal
	 *
	 * Comparison is primarily by score (ascending)
	 * If scores are equal, compare lexicographically by member
	 *
	 * E.g. (1.0, "apple") < (2.0, "banana")
	 *      (1.0, "apple") < (1.0, "banana")
	 *      (1.0, "apple") == (1.0, "apple")
	 */
	if i.Score < other.Score {
		return -1
	}
	if i.Score > other.Score {
		return 1
	}
	if i.Member < other.Member {
		return -1
	}
	if i.Member > other.Member {
		return 1
	}
	return 0
}

type Node struct {
	/*
	 * B+ Tree node
	 * Items: sorted list of key-value pairs
	 * Children: pointers to child nodes
	 * IsLeaf: true if it's a leaf node
	 * Parent: pointer to the parent node
	 * Next: for leaf nodes, pointer to the next leaf in sequence
	 */
	Items    []*Item
	Children []*Node
	IsLeaf   bool
	Parent   *Node
	Next     *Node
}

type BPlusTree struct {
	/*
	 * B+ Tree structure
	 * Root: pointer to the root node
	 * Degree: maximum number of children per node (M)
	 */
	Root   *Node
	Degree int
}

func NewBPlusTree(degree int) *BPlusTree {
	return &BPlusTree{
		Root:   &Node{IsLeaf: true},
		Degree: degree,
	}
}

func (t *BPlusTree) Score(member string) (float64, bool) {
	/*
	 * Find the score of a member in the B+ Tree
	 * Returns (score, true) if found, (0, false) if not found
	 */
	if len(member) == 0 {
		return 0, false
	}
	/*
	 * Find the first leaf node by traversing down the leftmost path
	 * Then iterate through leaf nodes to find the member
	 */
	node := t.Root
	for !node.IsLeaf {
		node = node.Children[0]
	}
	for node != nil {
		for _, item := range node.Items {
			if item.Member == member {
				return item.Score, true
			}
		}
		node = node.Next
	}
	return 0, false
}

func (t *BPlusTree) Add(score float64, member string) int {
	if len(member) == 0 {
		return 0
	}
	/*
	 * Start from the root and traverse down to the appropriate leaf node
	 * At each internal node, find the correct child pointer based on the score
	 */
	node := t.Root
	for !node.IsLeaf {
		i := 0
		for i < len(node.Items) && score >= node.Items[i].Score {
			i++
		}
		node = node.Children[i]
	}
	/*
	 * Now at the leaf node, check if the member already exists
	 * If it exists, update the score and return
	 * If not, insert the new item in sorted order
	 */
	for i, existingItem := range node.Items {
		if existingItem.Member == member {
			node.Items[i].Score = score
			return 1
		}
	}
	i := 0
	for i < len(node.Items) && score >= node.Items[i].Score {
		i++
	}
	item := &Item{Score: score, Member: member}
	node.Items = append(node.Items[:i], append([]*Item{item}, node.Items[i:]...)...)
	/*
	 * Split the node if it's over capacity
	 */
	if len(node.Items) > t.Degree-1 {
		t.splitNode(node)
	}
	return 1
}

func (t *BPlusTree) splitNode(node *Node) {
	/*
	 * Split a node that has exceeded the maximum number of items
	 * If the node is the root, create a new root
	 * If the node is a leaf, split and promote the first key of the new leaf
	 * If the node is internal, split and promote the median key
	 */
	if node.Parent == nil {
		t.splitRoot()
		return
	}
	if node.IsLeaf {
		t.splitLeaf(node)
	} else {
		t.splitInternal(node)
	}
}

func (t *BPlusTree) splitLeaf(node *Node) {
	medianIndex := len(node.Items) / 2
	/*
	 * Create a new sibling leaf node, move half the items to it
	 */
	newLeaf := &Node{
		Items:  node.Items[medianIndex:],
		IsLeaf: true,
		Parent: node.Parent,
		Next:   node.Next,
	}
	/*
	 * Keep only the first half of the items in the original node
	 */
	node.Items = node.Items[:medianIndex]
	/*
	 * Update the 'Next' pointer for sequential traversal
	 */
	node.Next = newLeaf
	/*
	 * Promote the first key of the new leaf to the parent
	 */
	parent := node.Parent
	promotedItem := newLeaf.Items[0]
	/*
	 * Find the insertion point in the parent node
	 */
	childIndex := 0
	for childIndex < len(parent.Children) {
		if parent.Children[childIndex] == node {
			break
		}
		childIndex++
	}
	/*
	 * Insert the promoted key and the new child node into the parent
	 */
	parent.Items = append(
		parent.Items[:childIndex],
		append([]*Item{promotedItem}, parent.Items[childIndex:]...)...,
	)
	parent.Children = append(
		parent.Children[:childIndex+1],
		append([]*Node{newLeaf}, parent.Children[childIndex+1:]...)...,
	)
	/*
	 * If the parent overflows, split it
	 */
	if len(parent.Items) > t.Degree-1 {
		t.splitNode(parent)
	}
}

func (t *BPlusTree) splitInternal(node *Node) {
	medianIndex := len(node.Items) / 2
	/*
	 * Create a new sibling internal node
	 */
	newInternal := &Node{
		IsLeaf: false,
		Parent: node.Parent,
	}
	/*
	 * Promote the median key to the parent
	 */
	promotedItem := node.Items[medianIndex]
	/*
	 * Move the second half of the items and children to the new node
	 */
	newInternal.Items = append(newInternal.Items, node.Items[medianIndex+1:]...)
	newInternal.Children = append(newInternal.Children, node.Children[medianIndex+1:]...)
	/*
	 * Trim the original node
	 */
	node.Items = node.Items[:medianIndex]
	node.Children = node.Children[:medianIndex+1]
	/*
	 * Update the parent pointers for the new children
	 */
	for _, child := range newInternal.Children {
		child.Parent = newInternal
	}
	/*
	 * Insert the promoted key and the new node into the parent
	 */
	parent := node.Parent
	childIndex := 0
	for childIndex < len(parent.Children) {
		if parent.Children[childIndex] == node {
			break
		}
		childIndex++
	}
	/*
	 * Insert the promoted key and the new child
	 */
	parent.Items = append(
		parent.Items[:childIndex],
		append([]*Item{promotedItem}, parent.Items[childIndex:]...)...,
	)
	parent.Children = append(
		parent.Children[:childIndex+1],
		append([]*Node{newInternal}, parent.Children[childIndex+1:]...)...,
	)
	/*
	 * If the parent overflows
	 */
	if len(parent.Items) > t.Degree-1 {
		t.splitNode(parent)
	}
}

func (t *BPlusTree) splitRoot() {
	oldRoot := t.Root
	newRoot := &Node{}
	/*
	 * Create a new root and set the old root as its first child
	 */
	t.Root = newRoot
	oldRoot.Parent = newRoot
	newRoot.Children = append(newRoot.Children, oldRoot)
	/*
	 * Split the old root node
	 */
	if oldRoot.IsLeaf {
		t.splitLeaf(oldRoot)
	} else {
		t.splitInternal(oldRoot)
	}
}

func (t *BPlusTree) GetRank(member string) int {
	rank := 0
	/*
	 * Find the first leaf node
	 */
	node := t.Root
	for !node.IsLeaf {
		node = node.Children[0]
	}
	/*
	 * Traverse all leaf nodes from the beginning
	 */
	for node != nil {
		for _, item := range node.Items {
			/*
			 * Check if found the member
			 */
			if item.Member == member {
				return rank
			}
			rank++
		}
		node = node.Next
	}
	return -1
}
