<p align="center">
  <img src="images-no-bg-preview%20(carve.photos).png" width="160" alt="CGM Logo">
</p>

# CGM — CLI Go Minecraft

![Go](https://shields.io)
![Linux](https://shields.io)
![License](https://shields.io)

Лёгкий консольный лаунчер Minecraft на Go для Linux. Без лишнего интерфейса и тяжелых зависимостей — запускается одной командой из терминала.

Lightweight terminal-based Minecraft launcher written in Go for Linux.

Guide/Гайд

---

## НА РУССКОМ ЯЗЫКЕ!!!

1. Распакуй в `home` или любую директорию!
2. Открой терминал (`Ctrl + Alt + T`)!
3. Перейди в папку (если распаковал в `home`):
```bash
cd CGM
```
4. Собери и установи лаунчер:
```bash
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o CGM .
sudo mv CGM /usr/local/bin/CGM
```
5. Запускай в любой директории командой:
```bash
CGM
```
6. Приятной игры :3

---

## IN ENGLISH!!!

1. Extract to `home` or any directory!
2. Open the terminal (`Ctrl + Alt + T`)!
3. Navigate to the folder (if extracted to `home`):
```bash
cd CGM
```
4. Build and install the launcher:
```bash
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o CGM .
sudo mv CGM /usr/local/bin/CGM
```
5. Run in any directory with the command:
```bash
CGM
```
6. Have fun :3
