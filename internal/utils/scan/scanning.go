package scan

type Row interface {
	Scan(...interface{}) error
}
