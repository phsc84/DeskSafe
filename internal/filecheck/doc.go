// Package filecheck has only tests: they give PDFs to the PDF tools and look at the results with programs that
// aren't DeskSafe's: Windows' PDF reader, pdftotext and, where it is there, veraPDF. In CI the PDFs are made up;
// scripts\check-files.ps1 takes those of a folder (docs/GUIDE-test.md).
package filecheck
