package images

type progressWriter struct {
	n        int64
	total    int64
	download *ongoingDownload
}

func (w *progressWriter) Write(d []byte) (n int, err error) {
	p := len(d)
	w.n += int64(p)
	w.download.progressChannel <- DownloadProgress{
		Current: w.n,
		Total:   w.total,
	}
	return p, nil
}
