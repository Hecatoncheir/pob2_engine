package build

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func (edit NotesEdit) validate() error {
	if !utf8.ValidString(edit.Text) || len(edit.Text) > MaxXMLSize {
		return fmt.Errorf("заметки должны быть текстом UTF-8 размером до 1 МиБ")
	}
	for _, character := range edit.Text {
		if !validXMLText(character) {
			return fmt.Errorf("заметки содержат символ, недопустимый в XML")
		}
	}
	return nil
}

func validXMLText(character rune) bool {
	return character == '\t' || character == '\n' || character == '\r' ||
		character >= 0x20 && character <= 0xD7FF ||
		character >= 0xE000 && character <= 0xFFFD ||
		character >= 0x10000 && character <= 0x10FFFF
}

// EditedNotes меняет только Notes и сохраняет расширения исходного XML.
func (d *Document) EditedNotes(edit Edit) (*Document, error) {
	if err := ValidateEdit(edit); err != nil {
		return nil, err
	}
	copy, err := d.copyForEdit()
	if err != nil {
		return nil, err
	}
	if err := copy.editNotes(*edit.Notes); err != nil {
		return nil, err
	}
	if _, err := copy.Export(); err != nil {
		return nil, err
	}
	return copy, nil
}

func (d *Document) editNotes(edit NotesEdit) error {
	notes, err := d.root.child("Notes")
	if err != nil {
		return err
	}
	if notes == nil {
		notes = newElement("Notes")
		d.root.parts = append(d.root.parts, part{element: notes})
	}
	notes.parts = []part{{text: strings.ReplaceAll(edit.Text, "\r\n", "\n")}}
	return nil
}
