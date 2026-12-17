package main

import (
	"archive/zip"
	"bufio"
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- типы ----------

type Config struct {
	Username string `json:"username"`
	RamMB    int    `json:"ram_mb"`
	Color    string `json:"color"`
	Lang     string `json:"lang"`
	JavaPath string `json:"java_path"` // пусто = автоопределение
}

type MojangVersion struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	URL  string `json:"url"`
}

type Artifact struct {
	Path string `json:"path"`
	URL  string `json:"url"`
	SHA1 string `json:"sha1"`
	Size int64  `json:"size"`
}

type Rule struct {
	Action string `json:"action"`
	OS     *struct {
		Name    string `json:"name"`
		Arch    string `json:"arch"`
		Version string `json:"version"`
	} `json:"os"`
	Features map[string]bool `json:"features"`
}

type Library struct {
	Name      string            `json:"name"`
	URL       string            `json:"url"`
	Rules     []Rule            `json:"rules"`
	Natives   map[string]string `json:"natives"`
	Downloads *struct {
		Artifact    *Artifact            `json:"artifact"`
		Classifiers map[string]*Artifact `json:"classifiers"`
	} `json:"downloads"`
}

type Arguments struct {
	Game []json.RawMessage `json:"game"`
	JVM  []json.RawMessage `json:"jvm"`
}

type VersionJSON struct {
	ID                 string `json:"id"`
	MainClass          string `json:"mainClass"`
	MinecraftArguments string `json:"minecraftArguments"`
	Arguments          *Arguments `json:"arguments"`
	AssetIndex struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	} `json:"assetIndex"`
	Downloads struct {
		Client Artifact `json:"client"`
	} `json:"downloads"`
	JavaVersion struct {
		MajorVersion int `json:"majorVersion"`
	} `json:"javaVersion"`
	Libraries []Library `json:"libraries"`
	Logging   struct {
		Client struct {
			Argument string `json:"argument"`
			File     struct {
				ID   string `json:"id"`
				SHA1 string `json:"sha1"`
				Size int64  `json:"size"`
				URL  string `json:"url"`
			} `json:"file"`
		} `json:"client"`
	} `json:"logging"`
}

type AssetIndex struct {
	Objects map[string]struct {
		Hash string `json:"hash"`
		Size int64  `json:"size"`
	} `json:"objects"`
	Virtual        bool `json:"virtual"`
	MapToResources bool `json:"map_to_resources"`
}

// ---------- глобалы ----------

const (
	manifestURL  = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"
	resourcesURL = "https://resources.download.minecraft.net"
	resetColor   = "\033[0m"
)

var colors = map[string]string{
	"purple": "\033[38;2;203;166;247m",
	"cyan":   "\033[38;2;137;220;235m",
	"green":  "\033[38;2;166;227;161m",
	"red":    "\033[38;2;243;139;168m",
	"yellow": "\033[38;2;249;226;175m",
	"white":  "\033[38;2;205;214;244m",
}

var (
	baseDir    string
	cfg        Config
	reader     = bufio.NewReader(os.Stdin)
	httpClient = &http.Client{Timeout: 5 * time.Minute, Transport: newTransport()}
)

// ---------- main и меню ----------

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Println("cannot find home dir:", err)
		os.Exit(1)
	}
	baseDir = filepath.Join(home, ".cgm")
	for _, d := range []string{"instances", "libraries", "assets/indexes", "assets/objects", "assets/log_configs", "cache"} {
		os.MkdirAll(filepath.Join(baseDir, d), 0755)
	}

	loadConfig()

	for {
		clearScreen()
		fmt.Println(c() + t("Добро пожаловать в CGM", "Welcome to CGM") + resetColor)
		fmt.Println(c() + t("1. Выбрать сборку", "1. Select instance") + resetColor)
		fmt.Println(c() + t("2. Скачать ваниллу", "2. Download vanilla") + resetColor)
		fmt.Println(c() + t("3. Скачать сборку (Modrinth)", "3. Download modpack (Modrinth)") + resetColor)
		fmt.Println(c() + t("4. Загрузить mrpack", "4. Install mrpack") + resetColor)
		fmt.Println(c() + t("5. Настройки", "5. Settings") + resetColor)
		fmt.Println(c() + t("6. Выход", "6. Exit") + resetColor)

		switch prompt("\n> ") {
		case "1":
			selectInstanceMenu()
		case "2":
			downloadVanillaMenu()
		case "3":
			modrinthMenu()
		case "4":
			installLocalMrpack()
		case "5":
			settingsMenu()
		case "6":
			clearScreen()
			os.Exit(0)
		}
	}
}

func inDevelopment() {
	clearScreen()
	fmt.Println(c() + t("Этот раздел пока в разработке...", "This feature is in development...") + resetColor)
	prompt(t("\nНажмите Enter для возврата...", "\nPress Enter to go back..."))
}

func showErr(prefix string, err error) {
	fmt.Println(c() + prefix + err.Error() + resetColor)
	prompt("\nEnter...")
}

func selectInstanceMenu() {
	for {
		clearScreen()
		instRoot := filepath.Join(baseDir, "instances")
		entries, _ := os.ReadDir(instRoot)

		var instances []string
		for _, e := range entries {
			if e.IsDir() {
				instances = append(instances, e.Name())
			}
		}

		if len(instances) == 0 {
			fmt.Println(c() + t("Установленных сборок пока нет.", "No instances installed yet.") + resetColor)
			prompt(t("\nНажмите Enter для возврата...", "\nPress Enter to go back..."))
			return
		}

		fmt.Println(c() + t("Выберите сборку для запуска:", "Select instance to launch:") + resetColor)
		for i, name := range instances {
			fmt.Printf(c()+"%2d. %s\n"+resetColor, i+1, name)
		}
		fmt.Println(c() + t(" 0. Назад", " 0. Back") + resetColor)

		ch := prompt("\n> ")
		if ch == "0" || ch == "" {
			return
		}
		idx, err := strconv.Atoi(ch)
		if err != nil || idx < 1 || idx > len(instances) {
			continue
		}

		launchInstance(filepath.Join(instRoot, instances[idx-1]))
		return
	}
}

// ---------- запуск игры ----------

func readVersion(instDir string) (*VersionJSON, error) {
	b, err := os.ReadFile(filepath.Join(instDir, "version.json"))
	if err != nil {
		return nil, err
	}
	var v VersionJSON
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	if v.MainClass == "" || v.ID == "" {
		return nil, fmt.Errorf("version.json: no mainClass/id")
	}
	return &v, nil
}

func launchInstance(instDir string) {
	clearScreen()
	v, err := readVersion(instDir)
	if err != nil {
		showErr(t("Ошибка чтения version.json: ", "version.json error: "), err)
		return
	}

	if err := ensureGameFiles(instDir, v); err != nil {
		showErr(t("Ошибка подготовки файлов: ", "Error preparing files: "), err)
		return
	}

	assetsRoot := filepath.Join(baseDir, "assets")
	gameAssets := assetsRoot
	if idx, err := loadAssetIndex(v.AssetIndex.ID); err == nil && idx.Virtual {
		gameAssets = filepath.Join(assetsRoot, "virtual", v.AssetIndex.ID)
	}

	nativesDir := filepath.Join(instDir, "natives")
	classpath := buildClasspath(instDir, v)
	uuid := offlineUUID(cfg.Username)

	vars := map[string]string{
		"auth_player_name":    cfg.Username,
		"version_name":        v.ID,
		"game_directory":      instDir,
		"assets_root":         assetsRoot,
		"game_assets":         gameAssets,
		"assets_index_name":   v.AssetIndex.ID,
		"auth_uuid":           uuid,
		"auth_access_token":   "0",
		"auth_session":        "token:0:" + uuid,
		"clientid":            "0",
		"auth_xuid":           "0",
		"user_type":           "legacy",
		"version_type":        "release",
		"user_properties":     "{}",
		"natives_directory":   nativesDir,
		"launcher_name":       "cgm",
		"launcher_version":    "1.0",
		"classpath":           classpath,
		"classpath_separator": ":",
		"library_directory":   filepath.Join(baseDir, "libraries"),
	}

	xms := 512
	if cfg.RamMB < xms {
		xms = cfg.RamMB
	}
	jvm := []string{fmt.Sprintf("-Xmx%dM", cfg.RamMB), fmt.Sprintf("-Xms%dM", xms)}
	var game []string

	if v.Arguments != nil {
		jvm = append(jvm, expandArgs(v.Arguments.JVM, vars)...)
		game = expandArgs(v.Arguments.Game, vars)
	} else {
		// старый формат (до 1.13)
		jvm = append(jvm, "-Djava.library.path="+nativesDir, "-cp", classpath)
		for _, f := range strings.Fields(v.MinecraftArguments) {
			game = append(game, substitute(f, vars))
		}
	}

	if lc := v.Logging.Client; lc.Argument != "" && lc.File.ID != "" {
		p := filepath.Join(baseDir, "assets", "log_configs", lc.File.ID)
		jvm = append(jvm, strings.ReplaceAll(lc.Argument, "${path}", p))
	}

	args := append(jvm, v.MainClass)
	args = append(args, game...)

	major := v.JavaVersion.MajorVersion
	if major == 0 {
		major = 8
	}
	javaBin, pre := resolveJava(major)

	fmt.Printf(c()+t("Запуск %s (Java %d: %s)...\n", "Launching %s (Java %d: %s)...\n")+resetColor, v.ID, major, javaBin)
	cmd := exec.Command(javaBin, append(pre, args...)...)
	cmd.Dir = instDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		fmt.Println(c() + t("\nИгра завершилась с ошибкой: ", "\nGame exited with error: ") + err.Error() + resetColor)
	}
	prompt(t("\nНажмите Enter для возврата в меню...", "\nPress Enter to return to menu..."))
}

func offlineUUID(name string) string {
	h := md5.Sum([]byte("OfflinePlayer:" + name))
	h[6] = h[6]&0x0f | 0x30
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

func buildClasspath(instDir string, v *VersionJSON) string {
	var cp []string
	seen := map[string]bool{}
	for _, l := range v.Libraries {
		a := libArtifact(l)
		if !rulesAllow(l.Rules) || a == nil {
			continue
		}
		p := filepath.Join(baseDir, "libraries", a.Path)
		if !seen[p] {
			seen[p] = true
			cp = append(cp, p)
		}
	}
	cp = append(cp, filepath.Join(instDir, "client.jar"))
	return strings.Join(cp, ":")
}

// ---------- правила и аргументы ----------

func (r Rule) applies() bool {
	if len(r.Features) > 0 {
		return false // никакие features (demo, custom resolution) не включены
	}
	if r.OS == nil {
		return true
	}
	if r.OS.Name != "" && r.OS.Name != "linux" {
		return false
	}
	if r.OS.Version != "" {
		return false
	}
	if r.OS.Arch != "" {
		want := r.OS.Arch
		if want == "x86" {
			want = "386"
		}
		if want != runtime.GOARCH {
			return false
		}
	}
	return true
}

func rulesAllow(rules []Rule) bool {
	if len(rules) == 0 {
		return true
	}
	allowed := false
	for _, r := range rules {
		if r.applies() {
			allowed = r.Action == "allow"
		}
	}
	return allowed
}

func substitute(s string, vars map[string]string) string {
	for k, val := range vars {
		s = strings.ReplaceAll(s, "${"+k+"}", val)
	}
	return s
}

func expandArgs(raw []json.RawMessage, vars map[string]string) []string {
	var out []string
	for _, r := range raw {
		var s string
		if json.Unmarshal(r, &s) == nil {
			out = append(out, substitute(s, vars))
			continue
		}
		var e struct {
			Rules []Rule          `json:"rules"`
			Value json.RawMessage `json:"value"`
		}
		if json.Unmarshal(r, &e) != nil || !rulesAllow(e.Rules) {
			continue
		}
		var one string
		var many []string
		if json.Unmarshal(e.Value, &one) == nil {
			out = append(out, substitute(one, vars))
		} else if json.Unmarshal(e.Value, &many) == nil {
			for _, m := range many {
				out = append(out, substitute(m, vars))
			}
		}
	}
	return out
}

// ---------- Java ----------

var numRe = regexp.MustCompile(`\d+`)

func parseJavaMajor(dirName string) int {
	if strings.Contains(dirName, "1.8") {
		return 8
	}
	for _, m := range numRe.FindAllString(dirName, -1) {
		n, _ := strconv.Atoi(m)
		if n >= 8 && n <= 99 {
			return n
		}
	}
	return 0
}

type javaCand struct {
	path  string
	major int
}

func scanJava() []javaCand {
	roots := []string{"/usr/lib/jvm", "/usr/lib64/jvm", "/usr/java", "/opt/java"}
	if strata, _ := filepath.Glob("/bedrock/strata/*/usr/lib/jvm"); strata != nil {
		roots = append(roots, strata...)
	}
	var out []javaCand
	for _, root := range roots {
		matches, _ := filepath.Glob(root + "/*/bin/java")
		for _, m := range matches {
			name := filepath.Base(filepath.Dir(filepath.Dir(m)))
			if mj := parseJavaMajor(name); mj > 0 {
				out = append(out, javaCand{m, mj})
			}
		}
	}
	return out
}

// Файлы из страты Bedrock нужно запускать через `strat <страта> <путь внутри страты>`.
func wrapStrata(path string) (string, []string) {
	const pfx = "/bedrock/strata/"
	if strings.HasPrefix(path, pfx) {
		rest := strings.TrimPrefix(path, pfx)
		if i := strings.Index(rest, "/"); i > 0 {
			return "strat", []string{rest[:i], rest[i:]}
		}
	}
	return path, nil
}

func resolveJava(major int) (string, []string) {
	if cfg.JavaPath != "" {
		return wrapStrata(cfg.JavaPath)
	}
	cands := scanJava()
	sort.Slice(cands, func(i, j int) bool { return cands[i].major < cands[j].major })
	for _, cd := range cands {
		if cd.major == major {
			return wrapStrata(cd.path)
		}
	}
	for _, cd := range cands { // подходящая более новая
		if cd.major > major {
			return wrapStrata(cd.path)
		}
	}
	if p, err := exec.LookPath("java"); err == nil {
		return p, nil
	}
	return "java", nil
}

// ---------- загрузка файлов ----------

type job struct {
	url, dest, sha1 string
	size            int64
}

const bmclMaven = "https://bmclapi2.bangbang93.com/maven/"

var (
	mirrorFirst bool     // если официальная мета Fabric/Quilt недоступна - библиотеки тоже сначала с зеркала
	altURLs     sync.Map // первичный URL -> упорядоченный список URL для попыток
)

func newTransport() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone() // сохраняет HTTPS_PROXY из окружения
	tr.TLSHandshakeTimeout = 30 * time.Second
	return tr
}

func fileOK(dest string, size int64) bool {
	st, err := os.Stat(dest)
	if err != nil || st.Size() == 0 {
		return false
	}
	return size <= 0 || st.Size() == size
}

func fetch(j job, u string) error {
	if err := os.MkdirAll(filepath.Dir(j.dest), 0755); err != nil {
		return err
	}
	resp, err := httpGet(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, u)
	}
	tmp := j.dest + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	h := sha1.New()
	_, err = io.Copy(io.MultiWriter(out, h), resp.Body)
	out.Close()
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if j.sha1 != "" && hex.EncodeToString(h.Sum(nil)) != strings.ToLower(j.sha1) {
		os.Remove(tmp)
		return fmt.Errorf("sha1 mismatch: %s", u)
	}
	return os.Rename(tmp, j.dest)
}

func downloadOne(j job) error {
	if fileOK(j.dest, j.size) {
		return nil
	}
	urls := []string{j.url}
	if v, ok := altURLs.Load(j.url); ok {
		urls = v.([]string)
	}
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		for _, u := range urls {
			if err = fetch(j, u); err == nil {
				return nil
			}
		}
		time.Sleep(time.Duration(attempt+1) * time.Second)
	}
	return err
}

func downloadAll(label string, jobs []job) error {
	var pending []job
	for _, j := range jobs {
		if !fileOK(j.dest, j.size) {
			pending = append(pending, j)
		}
	}
	if len(pending) == 0 {
		return nil
	}

	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		done     int
		failed   int
		firstErr error
	)
	sem := make(chan struct{}, 16)
	total := len(pending)

	for _, j := range pending {
		wg.Add(1)
		sem <- struct{}{}
		go func(j job) {
			defer wg.Done()
			defer func() { <-sem }()
			err := downloadOne(j)
			mu.Lock()
			done++
			if err != nil {
				failed++
				if firstErr == nil {
					firstErr = err
				}
			}
			fmt.Printf("\r"+c()+"%s %d/%d"+resetColor, label, done, total)
			mu.Unlock()
		}(j)
	}
	wg.Wait()
	fmt.Println()

	if failed > 0 {
		return fmt.Errorf("%d/%d: %v", failed, total, firstErr)
	}
	return nil
}

func downloadFile(url, dest string) error {
	return downloadOne(job{url: url, dest: dest})
}

func httpGet(u string) (*http.Response, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "cgm-launcher/1.0")
	return httpClient.Do(req)
}

func getJSON(u string, out any) ([]byte, error) {
	resp, err := httpGet(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return b, json.Unmarshal(b, out)
}

// ---------- подготовка файлов игры ----------

// Артефакт библиотеки: из downloads.artifact или по maven-координатам (Fabric/Quilt).
func libArtifact(l Library) *Artifact {
	if l.Downloads != nil && l.Downloads.Artifact != nil && l.Downloads.Artifact.Path != "" {
		return l.Downloads.Artifact
	}
	if l.Name == "" || l.URL == "" {
		return nil
	}
	parts := strings.Split(strings.SplitN(l.Name, "@", 2)[0], ":")
	if len(parts) < 3 {
		return nil
	}
	file := parts[1] + "-" + parts[2]
	if len(parts) >= 4 {
		file += "-" + parts[3]
	}
	path := strings.ReplaceAll(parts[0], ".", "/") + "/" + parts[1] + "/" + parts[2] + "/" + file + ".jar"
	base := l.URL
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	return &Artifact{Path: path, URL: base + path}
}

func nativeArtifact(l Library) *Artifact {
	if l.Natives == nil || l.Downloads == nil {
		return nil
	}
	cls, ok := l.Natives["linux"]
	if !ok {
		return nil
	}
	cls = strings.ReplaceAll(cls, "${arch}", "64")
	return l.Downloads.Classifiers[cls]
}

func loadAssetIndex(id string) (*AssetIndex, error) {
	b, err := os.ReadFile(filepath.Join(baseDir, "assets", "indexes", id+".json"))
	if err != nil {
		return nil, err
	}
	var idx AssetIndex
	if err := json.Unmarshal(b, &idx); err != nil {
		return nil, err
	}
	return &idx, nil
}

func ensureGameFiles(instDir string, v *VersionJSON) error {
	fmt.Println(c() + t("Проверка файлов игры...", "Checking game files...") + resetColor)
	nativesDir := filepath.Join(instDir, "natives")
	os.MkdirAll(nativesDir, 0755)
	libDir := filepath.Join(baseDir, "libraries")

	var jobs []job
	cl := v.Downloads.Client
	if cl.URL != "" {
		jobs = append(jobs, job{cl.URL, filepath.Join(instDir, "client.jar"), cl.SHA1, cl.Size})
	}

	var nativeJars []string
	for _, l := range v.Libraries {
		if !rulesAllow(l.Rules) {
			continue
		}
		if a := libArtifact(l); a != nil && a.URL != "" {
			u := a.URL
			if l.Downloads == nil || l.Downloads.Artifact == nil { // maven-библиотека загрузчика
				order := []string{a.URL, bmclMaven + a.Path}
				if mirrorFirst {
					order[0], order[1] = order[1], order[0]
				}
				u = order[0]
				altURLs.Store(u, order)
			}
			jobs = append(jobs, job{u, filepath.Join(libDir, a.Path), a.SHA1, a.Size})
		}
		if a := nativeArtifact(l); a != nil && a.URL != "" {
			dest := filepath.Join(libDir, a.Path)
			jobs = append(jobs, job{a.URL, dest, a.SHA1, a.Size})
			nativeJars = append(nativeJars, dest)
		}
	}

	if lf := v.Logging.Client.File; lf.URL != "" {
		jobs = append(jobs, job{lf.URL, filepath.Join(baseDir, "assets", "log_configs", lf.ID), lf.SHA1, lf.Size})
	}

	if err := downloadAll(t("Клиент и библиотеки", "Client and libraries"), jobs); err != nil {
		return err
	}
	for _, nj := range nativeJars {
		extractNatives(nj, nativesDir)
	}

	// ассеты
	if v.AssetIndex.URL == "" {
		return nil
	}
	idxPath := filepath.Join(baseDir, "assets", "indexes", v.AssetIndex.ID+".json")
	if err := downloadFile(v.AssetIndex.URL, idxPath); err != nil {
		return err
	}
	idx, err := loadAssetIndex(v.AssetIndex.ID)
	if err != nil {
		return err
	}

	var assetJobs []job
	for _, obj := range idx.Objects {
		if len(obj.Hash) < 2 {
			continue
		}
		prefix := obj.Hash[:2]
		assetJobs = append(assetJobs, job{
			url:  resourcesURL + "/" + prefix + "/" + obj.Hash,
			dest: filepath.Join(baseDir, "assets", "objects", prefix, obj.Hash),
			sha1: obj.Hash,
			size: obj.Size,
		})
	}
	if err := downloadAll(t("Ресурсы", "Assets"), assetJobs); err != nil {
		return err
	}

	// старые версии: ресурсы по "человеческим" путям
	if idx.Virtual || idx.MapToResources {
		for name, obj := range idx.Objects {
			src := filepath.Join(baseDir, "assets", "objects", obj.Hash[:2], obj.Hash)
			var dst string
			if idx.MapToResources {
				dst = filepath.Join(instDir, "resources", name)
			} else {
				dst = filepath.Join(baseDir, "assets", "virtual", v.AssetIndex.ID, name)
			}
			copyFile(src, dst)
		}
	}
	return nil
}

func copyFile(src, dst string) {
	if _, err := os.Stat(dst); err == nil {
		return
	}
	os.MkdirAll(filepath.Dir(dst), 0755)
	in, err := os.Open(src)
	if err != nil {
		return
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return
	}
	defer out.Close()
	io.Copy(out, in)
}

func extractNatives(jarPath, destDir string) {
	r, err := zip.OpenReader(jarPath)
	if err != nil {
		return
	}
	defer r.Close()
	for _, f := range r.File {
		if f.FileInfo().IsDir() || strings.HasPrefix(f.Name, "META-INF") {
			continue
		}
		outPath := filepath.Join(destDir, filepath.Base(f.Name))
		if _, err := os.Stat(outPath); err == nil {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		out, err := os.Create(outPath)
		if err == nil {
			io.Copy(out, rc)
			out.Close()
		}
		rc.Close()
	}
}

// ---------- установка ваниллы ----------

func downloadVanillaMenu() {
	clearScreen()
	fmt.Println(c() + t("Получение списка версий Mojang...", "Fetching Mojang versions...") + resetColor)

	var manifest struct {
		Versions []MojangVersion `json:"versions"`
	}
	if _, err := getJSON(manifestURL, &manifest); err != nil {
		showErr(t("Ошибка сети: ", "Network error: "), err)
		return
	}

	var branchOrder []string
	branches := make(map[string][]MojangVersion)

	for _, v := range manifest.Versions {
		if v.Type != "release" {
			continue
		}
		parts := strings.Split(v.ID, ".")
		branch := v.ID
		if len(parts) >= 2 {
			branch = parts[0] + "." + parts[1] + ".x"
		}
		if _, exists := branches[branch]; !exists {
			branchOrder = append(branchOrder, branch)
		}
		branches[branch] = append(branches[branch], v)
	}

	for {
		clearScreen()
		fmt.Println(c() + t("Выберите ветку версий:", "Select version branch:") + resetColor)
		for i, b := range branchOrder {
			fmt.Printf(c()+"%2d. %s (%d)\n"+resetColor, i+1, b, len(branches[b]))
		}
		fmt.Println(c() + t(" 0. Назад", " 0. Back") + resetColor)

		ch := prompt("\n> ")
		if ch == "0" || ch == "" {
			return
		}
		idx, err := strconv.Atoi(ch)
		if err != nil || idx < 1 || idx > len(branchOrder) {
			continue
		}

		sel := branchOrder[idx-1]
		if selectSubVersion(sel, branches[sel]) {
			return
		}
	}
}

func selectSubVersion(branchName string, versions []MojangVersion) bool {
	for {
		clearScreen()
		fmt.Printf(c()+t("Версии в ветке %s:\n", "Versions in %s:\n")+resetColor, branchName)
		for i, v := range versions {
			fmt.Printf(c()+"%2d. %s\n"+resetColor, i+1, v.ID)
		}
		fmt.Println(c() + t(" 0. Назад к веткам", " 0. Back to branches") + resetColor)

		ch := prompt("\n> ")
		if ch == "0" || ch == "" {
			return false
		}
		idx, err := strconv.Atoi(ch)
		if err != nil || idx < 1 || idx > len(versions) {
			continue
		}

		installVanillaVersion(versions[idx-1])
		return true
	}
}

func installVanillaVersion(ver MojangVersion) {
	clearScreen()
	fmt.Printf(c()+t("Загрузка метаданных для %s...\n", "Downloading metadata for %s...\n")+resetColor, ver.ID)

	var v VersionJSON
	raw, err := getJSON(ver.URL, &v)
	if err != nil {
		showErr(t("Ошибка загрузки метаданных: ", "Metadata error: "), err)
		return
	}

	instDir := filepath.Join(baseDir, "instances", "Vanilla-"+ver.ID)
	if err := os.MkdirAll(instDir, 0755); err != nil {
		showErr("", err)
		return
	}
	if err := os.WriteFile(filepath.Join(instDir, "version.json"), raw, 0644); err != nil {
		showErr("", err)
		return
	}

	if err := ensureGameFiles(instDir, &v); err != nil {
		showErr(t("Ошибка загрузки файлов игры: ", "Error downloading game files: "), err)
		return
	}

	fmt.Printf(c()+t("\nГотово! Ванилла %s установлена.\n", "\nDone! Vanilla %s installed.\n")+resetColor, ver.ID)
	prompt(t("\nНажмите Enter для возврата в меню...", "\nPress Enter to return to menu..."))
}


// ---------- Modrinth ----------

const (
	modrinthAPI = "https://api.modrinth.com/v2"
	pageSize    = 10
)

type mrHit struct {
	ProjectID   string `json:"project_id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Downloads   int    `json:"downloads"`
}

type mrSearch struct {
	Hits      []mrHit `json:"hits"`
	TotalHits int     `json:"total_hits"`
}

type mrFile struct {
	URL      string `json:"url"`
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
	Hashes   struct {
		SHA1 string `json:"sha1"`
	} `json:"hashes"`
}

type mrVersion struct {
	ID            string   `json:"id"`
	VersionNumber string   `json:"version_number"`
	Files         []mrFile `json:"files"`
}

type mrIndex struct {
	Name         string            `json:"name"`
	VersionID    string            `json:"versionId"`
	Dependencies map[string]string `json:"dependencies"`
	Files        []struct {
		Path   string `json:"path"`
		Hashes struct {
			SHA1 string `json:"sha1"`
		} `json:"hashes"`
		Env *struct {
			Client string `json:"client"`
		} `json:"env"`
		Downloads []string `json:"downloads"`
		FileSize  int64    `json:"fileSize"`
	} `json:"files"`
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// 1-10 выбрать, 0 назад (на первой странице - в меню), 11 вперёд, 99 выход
func modrinthMenu() {
	page := 0
	for {
		clearScreen()
		fmt.Println(c() + t("Загрузка списка Modrinth...", "Loading Modrinth list...") + resetColor)

		facets := url.QueryEscape(`[["project_type:modpack"]]`)
		u := fmt.Sprintf("%s/search?facets=%s&index=downloads&limit=%d&offset=%d", modrinthAPI, facets, pageSize, page*pageSize)
		var res mrSearch
		if _, err := getJSON(u, &res); err != nil {
			showErr(t("Ошибка Modrinth: ", "Modrinth error: "), err)
			return
		}
		pages := (res.TotalHits + pageSize - 1) / pageSize

		clearScreen()
		fmt.Printf(c()+t("Сборки Modrinth — страница %d/%d\n\n", "Modrinth modpacks — page %d/%d\n\n")+resetColor, page+1, pages)
		for i, h := range res.Hits {
			fmt.Printf(c()+"%2d. %s\n"+resetColor, i+1, trunc(h.Title, 50))
			fmt.Printf(c()+"    %s\n"+resetColor, trunc(h.Description, 60))
		}
		fmt.Println()
		fmt.Println(c() + t(" 0. Назад", " 0. Back") + resetColor)
		fmt.Println(c() + t("11. Вперёд", "11. Next") + resetColor)
		fmt.Println(c() + t("99. Выход", "99. Exit") + resetColor)

		ch := prompt("\n> ")
		switch ch {
		case "99":
			return
		case "0":
			if page == 0 {
				return
			}
			page--
		case "11":
			if (page+1)*pageSize < res.TotalHits {
				page++
			}
		default:
			n, err := strconv.Atoi(ch)
			if err == nil && n >= 1 && n <= len(res.Hits) {
				installModrinthPack(res.Hits[n-1])
				return
			}
		}
	}
}

func installModrinthPack(h mrHit) {
	clearScreen()
	fmt.Printf(c()+t("Поиск последней версии %s...\n", "Looking up latest version of %s...\n")+resetColor, h.Title)

	var versions []mrVersion
	if _, err := getJSON(fmt.Sprintf("%s/project/%s/version", modrinthAPI, h.ProjectID), &versions); err != nil {
		showErr(t("Ошибка Modrinth: ", "Modrinth error: "), err)
		return
	}

	var file *mrFile
	var ver mrVersion
	for _, v := range versions {
		for i := range v.Files {
			if strings.HasSuffix(strings.ToLower(v.Files[i].Filename), ".mrpack") {
				f := v.Files[i]
				file, ver = &f, v
				break
			}
		}
		if file != nil {
			break
		}
	}
	if file == nil {
		showErr("", fmt.Errorf("no .mrpack file found"))
		return
	}

	fmt.Printf(c()+t("Версия: %s\n", "Version: %s\n")+resetColor, ver.VersionNumber)
	packPath := filepath.Join(baseDir, "cache", ver.ID+".mrpack")
	if err := downloadOne(job{file.URL, packPath, file.Hashes.SHA1, file.Size}); err != nil {
		showErr(t("Ошибка скачивания сборки: ", "Pack download error: "), err)
		return
	}

	if err := installMrpackFile(packPath); err != nil {
		showErr(t("Ошибка установки: ", "Install error: "), err)
		return
	}
	prompt(t("\nГотово! Enter для возврата в меню...", "\nDone! Press Enter to return to menu..."))
}

func installLocalMrpack() {
	clearScreen()
	p := prompt(t("Путь к .mrpack файлу: ", "Path to .mrpack file: "))
	if p == "" {
		return
	}
	if strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		p = filepath.Join(home, p[2:])
	}
	if err := installMrpackFile(p); err != nil {
		showErr(t("Ошибка установки: ", "Install error: "), err)
		return
	}
	prompt(t("\nГотово! Enter для возврата в меню...", "\nDone! Press Enter to return to menu..."))
}

func safeJoin(root, rel string) (string, bool) {
	root = filepath.Clean(root)
	p := filepath.Join(root, filepath.FromSlash(rel))
	if p != root && !strings.HasPrefix(p, root+string(os.PathSeparator)) {
		return "", false
	}
	return p, true
}

var badName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func fetchVanillaVersion(id string) (*VersionJSON, error) {
	var manifest struct {
		Versions []MojangVersion `json:"versions"`
	}
	if _, err := getJSON(manifestURL, &manifest); err != nil {
		return nil, err
	}
	for _, mv := range manifest.Versions {
		if mv.ID == id {
			var v VersionJSON
			if _, err := getJSON(mv.URL, &v); err != nil {
				return nil, err
			}
			return &v, nil
		}
	}
	return nil, fmt.Errorf("minecraft %s not found", id)
}

func mergeLoader(base, prof *VersionJSON) *VersionJSON {
	out := *base
	out.ID = prof.ID
	if prof.MainClass != "" {
		out.MainClass = prof.MainClass
	}
	out.Libraries = append(append([]Library{}, prof.Libraries...), base.Libraries...)
	if prof.Arguments != nil {
		a := Arguments{}
		if base.Arguments != nil {
			a.Game = append(a.Game, base.Arguments.Game...)
			a.JVM = append(a.JVM, base.Arguments.JVM...)
		}
		a.Game = append(a.Game, prof.Arguments.Game...)
		a.JVM = append(a.JVM, prof.Arguments.JVM...)
		out.Arguments = &a
	}
	return &out
}

func installMrpackFile(path string) error {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer zr.Close()

	var index mrIndex
	found := false
	for _, f := range zr.File {
		if f.Name == "modrinth.index.json" {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			err = json.NewDecoder(rc).Decode(&index)
			rc.Close()
			if err != nil {
				return err
			}
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("modrinth.index.json not found")
	}

	deps := index.Dependencies
	mc := deps["minecraft"]
	if mc == "" {
		return fmt.Errorf("no minecraft version in pack")
	}
	if deps["forge"] != "" || deps["neoforge"] != "" {
		return fmt.Errorf(t("Forge/NeoForge пока не поддерживается (только Fabric, Quilt и ванилла)", "Forge/NeoForge is not supported yet (Fabric, Quilt and vanilla only)"))
	}

	fmt.Println(c() + t("Подготовка версии Minecraft и загрузчика...", "Preparing Minecraft and loader...") + resetColor)
	final, err := fetchVanillaVersion(mc)
	if err != nil {
		return err
	}
	var loaderURLs []string
	if lv := deps["fabric-loader"]; lv != "" {
		tail := fmt.Sprintf("/versions/loader/%s/%s/profile/json", url.PathEscape(mc), url.PathEscape(lv))
		loaderURLs = []string{
			"https://meta.fabricmc.net/v2" + tail,
			"https://bmclapi2.bangbang93.com/fabric-meta/v2" + tail,
		}
	} else if lv := deps["quilt-loader"]; lv != "" {
		tail := fmt.Sprintf("/versions/loader/%s/%s/profile/json", url.PathEscape(mc), url.PathEscape(lv))
		loaderURLs = []string{
			"https://meta.quiltmc.org/v3" + tail,
			"https://bmclapi2.bangbang93.com/quilt-meta/v3" + tail,
		}
	}
	if loaderURLs != nil {
		var prof VersionJSON
		var lastErr error
		ok := false
		for i, u := range loaderURLs {
			if _, lastErr = getJSON(u, &prof); lastErr == nil {
				ok = true
				mirrorFirst = i > 0
				break
			}
		}
		if !ok {
			return fmt.Errorf("loader profile: %w", lastErr)
		}
		final = mergeLoader(final, &prof)
	}

	name := badName.ReplaceAllString(index.Name+"-"+index.VersionID, "_")
	instDir := filepath.Join(baseDir, "instances", name)
	if err := os.MkdirAll(instDir, 0755); err != nil {
		return err
	}
	vb, err := json.MarshalIndent(final, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(instDir, "version.json"), vb, 0644); err != nil {
		return err
	}

	// моды и прочие файлы сборки
	var jobs []job
	for _, f := range index.Files {
		if f.Env != nil && f.Env.Client == "unsupported" {
			continue
		}
		if len(f.Downloads) == 0 {
			continue
		}
		dest, ok := safeJoin(instDir, f.Path)
		if !ok {
			continue
		}
		jobs = append(jobs, job{f.Downloads[0], dest, f.Hashes.SHA1, f.FileSize})
	}
	if err := downloadAll(t("Моды", "Mods"), jobs); err != nil {
		return err
	}

	// overrides поверх
	for _, prefix := range []string{"overrides/", "client-overrides/"} {
		for _, f := range zr.File {
			if !strings.HasPrefix(f.Name, prefix) || f.FileInfo().IsDir() {
				continue
			}
			dest, ok := safeJoin(instDir, strings.TrimPrefix(f.Name, prefix))
			if !ok {
				continue
			}
			os.MkdirAll(filepath.Dir(dest), 0755)
			rc, err := f.Open()
			if err != nil {
				continue
			}
			out, err := os.Create(dest)
			if err == nil {
				io.Copy(out, rc)
				out.Close()
			}
			rc.Close()
		}
	}

	return ensureGameFiles(instDir, final)
}

// ---------- настройки ----------

func settingsMenu() {
	for {
		clearScreen()
		javaShown := cfg.JavaPath
		if javaShown == "" {
			javaShown = "auto"
		}
		fmt.Println(c() + t("Настройки", "Settings") + resetColor)
		fmt.Printf(c()+"1. %s (%d MB)\n"+resetColor, t("ОЗУ", "RAM"), cfg.RamMB)
		fmt.Printf(c()+"2. %s (%s)\n"+resetColor, t("Цвет символов", "Color"), cfg.Color)
		fmt.Printf(c()+"3. %s (%s)\n"+resetColor, t("Язык", "Language"), strings.ToUpper(cfg.Lang))
		fmt.Printf(c()+"4. %s (%s)\n"+resetColor, t("Никнейм", "Username"), cfg.Username)
		fmt.Printf(c()+"5. %s (%s)\n"+resetColor, "Java", javaShown)
		fmt.Println(c() + t("6. Назад", "6. Back") + resetColor)

		switch prompt("\n> ") {
		case "1":
			val := prompt(t("Введите ОЗУ в МБ (например 4096): ", "Enter RAM in MB (e.g. 4096): "))
			if mb, err := strconv.Atoi(val); err == nil && mb >= 512 {
				cfg.RamMB = mb
				saveConfig()
			}
		case "2":
			fmt.Println(c() + "purple, cyan, green, red, yellow, white" + resetColor)
			col := strings.ToLower(prompt(t("Введите цвет: ", "Enter color: ")))
			if _, ok := colors[col]; ok {
				cfg.Color = col
				saveConfig()
			}
		case "3":
			if cfg.Lang == "ru" {
				cfg.Lang = "en"
			} else {
				cfg.Lang = "ru"
			}
			saveConfig()
		case "4":
			nick := prompt(t("Введите никнейм: ", "Enter username: "))
			if nick != "" && !strings.ContainsAny(nick, " \t") {
				cfg.Username = nick
				saveConfig()
			}
		case "5":
			p := prompt(t("Путь к java (или auto): ", "Path to java (or auto): "))
			if p == "auto" {
				cfg.JavaPath = ""
				saveConfig()
			} else if p != "" {
				cfg.JavaPath = p
				saveConfig()
			}
		case "6", "":
			return
		}
	}
}

// ---------- утилиты и конфиг ----------

func c() string {
	if val, ok := colors[cfg.Color]; ok {
		return val
	}
	return colors["purple"]
}

func t(ru, en string) string {
	if cfg.Lang == "en" {
		return en
	}
	return ru
}

func clearScreen() {
	fmt.Print("\033[H\033[2J\033[3J") // 3J стирает ещё и историю прокрутки
}

func prompt(label string) string {
	fmt.Print(c() + label + resetColor)
	text, err := reader.ReadString('\n')
	if err != nil && text == "" {
		fmt.Println()
		os.Exit(0) // stdin закрыт (Ctrl+D)
	}
	return strings.TrimSpace(text)
}

func loadConfig() {
	cfg = Config{Username: "Player", RamMB: 4096, Color: "purple", Lang: "ru"}
	data, err := os.ReadFile(filepath.Join(baseDir, "config.json"))
	if err == nil {
		json.Unmarshal(data, &cfg)
	}
	if cfg.Username == "" {
		cfg.Username = "Player"
	}
	if cfg.RamMB < 512 {
		cfg.RamMB = 4096
	}
	if _, ok := colors[cfg.Color]; !ok {
		cfg.Color = "purple"
	}
	if cfg.Lang != "ru" && cfg.Lang != "en" {
		cfg.Lang = "ru"
	}
	saveConfig()
}

func saveConfig() {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return
	}
	os.WriteFile(filepath.Join(baseDir, "config.json"), data, 0644)
}