package serdes

type Deserializer interface {
	Deserialize(data []byte) (DesData, error)
	// DeserializeRecord deserializes the value of a record, the schema id of which may be in a header.
	DeserializeRecord(headers []Header, data []byte) (DesData, error)
}
