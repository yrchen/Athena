package terminal

type Key byte

const (
	KeyUp Key = iota + 1
	KeyDown
	KeyOpen
	KeyBack
	KeyNextPage
	KeyPrevPage
	KeyQuit
	KeyCategories
	KeySearch
	KeySearchNext
	KeySearchPrev
	KeyArchive
)

func ReadKey(readByte func() (byte, error)) (Key, error) {
	for {
		char, err := readByte()
		if err != nil {
			return 0, err
		}
		switch char {
		case '\n':
			return KeyOpen, nil
		case 'a', 'A':
			return KeyArchive, nil
		case 's', 'S':
			return KeySearch, nil
		case 'n', 'N':
			return KeySearchNext, nil
		case 'p', 'P':
			return KeySearchPrev, nil
		case 'c', 'C':
			return KeyCategories, nil
		case 'q', 'Q', 3:
			return KeyQuit, nil
		case ' ':
			return KeyNextPage, nil
		case 27:
			prefix, err := readByte()
			if err != nil {
				return 0, err
			}
			if prefix != '[' && prefix != 'O' {
				continue
			}
			code, err := readByte()
			if err != nil {
				return 0, err
			}
			switch code {
			case 'A':
				return KeyUp, nil
			case 'B':
				return KeyDown, nil
			case 'C':
				return KeyOpen, nil
			case 'D':
				return KeyBack, nil
			case '5', '6':
				suffix, err := readByte()
				if err != nil {
					return 0, err
				}
				if suffix == '~' {
					if code == '5' {
						return KeyPrevPage, nil
					}
					return KeyNextPage, nil
				}
			}
		}
	}
}
