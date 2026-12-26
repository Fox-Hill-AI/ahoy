package hat

import (
	"fmt"
	"os"
)

// Cards are the sound cards of this computer.
func Cards() ([]Card, error) {
	cards, err := os.ReadFile("/proc/asound/cards")
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	parts, err := os.ReadFile("/proc/asound/pcm")
	if err != nil {
		return nil, err
	}
	return list(string(cards), string(parts), func(n string) bool {
		_, err := os.Stat(fmt.Sprintf("/proc/asound/card%s/usbid", n))
		return err == nil
	}), nil
}

func find(c Config) (place, error) {
	all, err := Cards()
	if err != nil {
		return place{}, err
	}
	return choose(c, all)
}
