package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/coder/websocket"
	gonanoid "github.com/matoous/go-nanoid/v2"
	"html/template"
	"log"
	"net"
	"net/http"
)

var rooms = map[string]map[string]*websocket.Conn{}

func main() {
	localApi := GetLocalIP()
	http.HandleFunc("/ws", echoHandler)
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		tpls, err := template.New("").ParseFiles("templates/index.gohtml", "templates/layout.gohtml")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		if err := tpls.ExecuteTemplate(w, "layout.gohtml", nil); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		return
	})
	http.HandleFunc("/create-room", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			roomId := r.FormValue("room_id")
			if roomId == "" {
				var err error
				roomId, err = generateRoomCode()
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
				}
			}
			_, ok := rooms[roomId]
			if !ok {
				rooms[roomId] = map[string]*websocket.Conn{}
			}
			log.Println("Actived rooms:", rooms)
			http.SetCookie(w, &http.Cookie{
				Name:  "user_tag",
				Value: r.FormValue("user_tag"),
				Path:  "/",
			})
			http.Redirect(w, r, fmt.Sprintf("/rooms/%s", roomId), http.StatusFound)
			return
		}
	})
	http.HandleFunc("/rooms/{room_id}", func(w http.ResponseWriter, r *http.Request) {
		roomId := r.PathValue("room_id")
		userTag, err := r.Cookie("user_tag")
		if err != nil {
			if errors.Is(err, http.ErrNoCookie) {
				http.Redirect(w, r, fmt.Sprintf("/?room_id=%s", roomId), http.StatusSeeOther)
			}
			return
		}

		_, ok := rooms[roomId]
		if !ok {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		tpls, err := template.New("").ParseFiles("templates/room-chat.gohtml", "templates/layout.gohtml")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		if err := tpls.ExecuteTemplate(w, "layout.gohtml", map[string]any{
			"RoomId":   roomId,
			"UserTag":  userTag.Value,
			"LocalApi": localApi,
		}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		return
	})

	fmt.Printf("Local IP Address: http://%s:8080\n", localApi)
	fmt.Println("Echo server started on port ws://localhost:8080/ws")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func generateRoomCode() (string, error) {
	id, err := gonanoid.New(5)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("room-%s", id), nil
}

func echoHandler(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // Testing purposes
	})
	if err != nil {
		log.Println("Failed to accept websocket connection:", err)
		return
	}

	defer func() {
		if err := conn.Close(websocket.StatusNormalClosure, ""); err != nil {
			log.Println("Failed to close websocket connection:", err)
		}
	}()

	for {
		_, data, err := conn.Read(r.Context())
		if websocket.CloseStatus(err) != -1 {
			log.Println("Connection closed:", err)
			return
		}
		if err != nil {
			log.Println("Read message error:", err)
			return
		}

		event := struct {
			RequestType           string `json:"request_type"`
			MessageToRoomTypeData struct {
				RoomId  string `json:"room_id"`
				Message string `json:"message"`
				UserTag string `json:"user_tag"`
			} `json:"message_to_room_type_data"`
			SuscribeTypeData struct {
				RoomId  string `json:"room_id"`
				UserTag string `json:"user_tag"`
			} `json:"suscribe_type_data"`
		}{}

		if err := json.Unmarshal(data, &event); err != nil {
			log.Println("Failed to unmarshal message:", err)
			return
		}

		switch event.RequestType {
		case "suscribe_room":
			roomId := event.SuscribeTypeData.RoomId
			roomConns, ok := rooms[roomId]
			if !ok {
				log.Println("Room not found:", roomId)
				return
			}
			userTag := event.SuscribeTypeData.UserTag

			roomConns[userTag] = conn

			log.Println("chat room connections")
			log.Println(rooms)
		case "message_to_room":
			roomId := event.MessageToRoomTypeData.RoomId
			roomConns, isRoomExists := rooms[roomId]
			if !isRoomExists {
				log.Println("Room not found:", roomId)
				return
			}
			for key, conn := range roomConns {
				go func() {
					if err := conn.Write(r.Context(), websocket.MessageText, data); err != nil {
						log.Println("Failed to write message:", key, err)
					}
				}()
			}
		}

		log.Println("Received message:", string(data))

	}
}

func GetLocalIP() net.IP {
	conn, err := net.Dial("udp", "8.8.8.8:80") // Connect to a public DNS server
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	localAddress := conn.LocalAddr().(*net.UDPAddr)
	return localAddress.IP
}
