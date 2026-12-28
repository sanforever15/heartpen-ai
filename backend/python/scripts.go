package python

import (
	_ "embed"
)

//go:embed worker.py
var LibraryWorker string

//go:embed vector.py
var VectorWorker string
