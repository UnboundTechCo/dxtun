package names

import "sync"

// memory keeps what was used last, up to about a number of entries. It is two
// maps: when the young one is half the number, it takes the place of the old
// one, whose entries are forgotten unless they were used meanwhile.
type memory[K comparable, V any] struct {
	access     sync.Mutex
	half       int
	young, old map[K]V
}

func newMemory[K comparable, V any](size int) *memory[K, V] {
	return &memory[K, V]{half: max(size/2, 1), young: map[K]V{}}
}

func (m *memory[K, V]) get(key K) (value V, found bool) {
	m.access.Lock()
	defer m.access.Unlock()
	if value, found = m.young[key]; found {
		return value, true
	}
	if value, found = m.old[key]; found {
		m.put(key, value)
	}
	return value, found
}

// change sets key to what with makes of its value so far.
func (m *memory[K, V]) change(key K, with func(before V) V) {
	m.access.Lock()
	defer m.access.Unlock()
	before, found := m.young[key]
	if !found {
		before = m.old[key]
	}
	m.put(key, with(before))
}

// put needs the lock.
func (m *memory[K, V]) put(key K, value V) {
	if _, found := m.young[key]; !found && len(m.young) >= m.half {
		m.young, m.old = make(map[K]V, m.half), m.young
	}
	m.young[key] = value
}

func (m *memory[K, V]) forget() {
	m.access.Lock()
	defer m.access.Unlock()
	m.young, m.old = map[K]V{}, nil
}
