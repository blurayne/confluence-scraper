package types

// Ancestor is a dedicated struct to unify the type definition for Page.Ancestors
// and the containsAncestor function argument, resolving the type mismatch error.
type Ancestor struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
}

type Author struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
}

type Space struct {
	Name     string `json:"name"`
	Homepage struct {
		ID string `json:"id"`
	} `json:"homepage"`
}

type Page struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Type   string `json:"type"`
	Author Author `json:"author"`
	Body   struct {
		Storage struct {
			Value          string `json:"value"`
			Representation string `json:"representation"`
		} `json:"storage"`
		AnonymousExportView struct {
			Value          string `json:"value"`
			Representation string `json:"representation"`
		} `json:"anonymous_export_view"`
		StyledView struct {
			Value          string `json:"value"`
			Representation string `json:"representation"`
		} `json:"styled_view"`
		ExportView struct {
			Value          string `json:"value"`
			Representation string `json:"representation"`
		} `json:"export_view"`
	} `json:"body"`
	Children struct {
		Page struct {
			Results []struct {
				ID    string `json:"id"`
				Type  string `json:"type"`
				Title string `json:"title"`
			} `json:"results"`
		} `json:"page"`
	} `json:"children"`
	Ancestors []Ancestor // Changed to use the dedicated Ancestor struct
	Links     struct {
		WebUI string `json:"webui"`
	} `json:"_links"`
}

type Results struct {
	Results []Page `json:"results"`
	Next    string `json:"next"`
}

// TOCEntry represents a single node in the Table of Contents hierarchy.
type TOCEntry struct {
	PageID   string
	Title    string
	Slug     string
	Children []*TOCEntry
}

// PdftkBookmarkEntry represents the flat list of bookmarks required by PDFtk.
type PdftkBookmarkEntry struct {
	Level int
	Title string
	Page  int // 1-based page number in the final merged document
}

// QpdfOutlineEntry represents the structure for QPDF's outline/bookmark JSON format.
type QpdfOutlineEntry struct {
	Title string `json:"title"`
	// Destination must be a 1-based page number for qpdf's outline format.
	Destination string             `json:"destination"`
	Children    []QpdfOutlineEntry `json:"children,omitempty"`
}

// OrderedPageEntry is a flat structure used to serialize the final merge order and page offsets.
type OrderedPageEntry struct {
	Index       int    `json:"index"`
	PageID      string `json:"page_id"`
	Title       string `json:"title"`
	Slug        string `json:"slug"`
	StartPage   int    `json:"start_page_1_based"` // The 1-based page number in the final document
}
