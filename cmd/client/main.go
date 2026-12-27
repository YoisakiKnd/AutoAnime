// Command client is the native desktop and browser (js/wasm) AutoAnime UI.
package main

import (
	"log"

	"autoanime/internal/ui"
	"github.com/egoist/mygo"
	myui "github.com/egoist/mygo/ui"
)

func main() {
	mygo.App.SetName("AutoAnime")
	mygo.App.WhenReady(func() {
		app := ui.New()
		win := mygo.NewWindow(mygo.WindowOptions{
			Title: "AutoAnime · 追番工作台", Width: 1120, Height: 780, MinWidth: 340, MinHeight: 440,
			BackgroundColor: "#f5f6fb", Content: myui.View(app.View),
		})
		win.OnClosed(app.Close)
		app.Start(win.Update)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
