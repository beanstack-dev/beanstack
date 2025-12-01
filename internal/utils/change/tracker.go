package change

import "github.com/google/uuid"

type ChangeType int

const (
	Added ChangeType = iota
	Updated
	Deleted
)

type Entry struct {
	changeType ChangeType
	itemType   int
	id         uuid.UUID
	item       any
}

func NewEntry(changeType ChangeType, itemType int, id uuid.UUID, item any) *Entry {
	return &Entry{
		changeType: changeType,
		itemType:   itemType,
		id:         id,
		item:       item,
	}
}

func (e *Entry) GetChangeType() ChangeType {
	return e.changeType
}

func (e *Entry) GetItemType() int {
	return e.itemType
}

func (e *Entry) GetId() uuid.UUID {
	return e.id
}

func (e *Entry) GetItem() any {
	return e.item
}

type Tracker struct {
	entries []*Entry
}

func NewTracker() *Tracker {
	return &Tracker{
		entries: []*Entry{},
	}
}

func (t *Tracker) Add(entry *Entry) {
	t.entries = append(t.entries, entry)
}

func (t *Tracker) GetChanges() []*Entry {
	return t.entries
}
