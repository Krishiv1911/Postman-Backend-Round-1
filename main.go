package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

var key string

type sItem struct {
	Title  string `json:"Title"`
	ImdbID string `json:"imdbID"`
	Type   string `json:"Type"`
}

type sResp struct {
	Search   []sItem `json:"Search"`
	Response string  `json:"Response"`
	Error    string  `json:"Error"`
}

func main() {
	_ = godotenv.Load()
	key = os.Getenv("OMDB_API_KEY")
	if key == "" {
		fmt.Println("OMDB_API_KEY missing in .env")
		return
	}

	r := gin.Default()
	r.GET("/api/movie", movieH)
	r.GET("/api/episode", epH)
	r.GET("/api/movies/genre", genreH)
	r.GET("/api/recommend", recH)
	r.Run(":8080")
}

func omdb(params map[string]string) string {
	v := url.Values{}
	v.Set("apikey", key)
	for k, val := range params {
		v.Set(k, val)
	}
	return "http://www.omdbapi.com/?" + v.Encode()
}

func grab(url string, out interface{}) error {
	res, err := http.Get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return json.NewDecoder(res.Body).Decode(out)
}

func movieH(c *gin.Context) {
	t := c.Query("title")
	if t == "" {
		c.JSON(400, gin.H{"error": "title required"})
		return
	}
	u := omdb(map[string]string{"t": t, "plot": "full"})
	var m map[string]interface{}
	if err := grab(u, &m); err != nil || m["Response"] == "False" {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	c.JSON(200, gin.H{
		"Title":    m["Title"],
		"Year":     m["Year"],
		"Plot":     m["Plot"],
		"Country":  m["Country"],
		"Awards":   m["Awards"],
		"Director": m["Director"],
		"Ratings":  m["Ratings"],
	})
}

func epH(c *gin.Context) {
	show := c.Query("series_title")
	s := c.Query("season")
	e := c.Query("episode_number")
	if show == "" || s == "" || e == "" {
		c.JSON(400, gin.H{"error": "params missing"})
		return
	}
	u := omdb(map[string]string{"t": show, "Season": s, "Episode": e, "plot": "full"})
	var data map[string]interface{}
	if err := grab(u, &data); err != nil || data["Response"] == "False" {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	c.JSON(200, gin.H{
		"Title":      data["Title"],
		"Season":     data["Season"],
		"Episode":    data["Episode"],
		"Released":   data["Released"],
		"Plot":       data["Plot"],
		"imdbRating": data["imdbRating"],
	})
}

func runS(q string, p int) []sItem {
	u := omdb(map[string]string{"s": q, "type": "movie", "page": strconv.Itoa(p)})
	var sr sResp
	if err := grab(u, &sr); err != nil || sr.Response == "False" {
		return nil
	}
	return sr.Search
}

func byID(id string) (map[string]interface{}, error) {
	u := omdb(map[string]string{"i": id, "plot": "short"})
	var m map[string]interface{}
	if err := grab(u, &m); err != nil || m["Response"] == "False" {
		return nil, fmt.Errorf("not found")
	}
	return m, nil
}

func byTitle(t string) (map[string]interface{}, error) {
	u := omdb(map[string]string{"t": t, "plot": "short"})
	var m map[string]interface{}
	if err := grab(u, &m); err == nil && m["Response"] == "True" {
		return m, nil
	}
	for i := 1; i <= 2; i++ {
		items := runS(t, i)
		for _, it := range items {
			if it.Type != "movie" || it.ImdbID == "" {
				continue
			}
			if mm, err := byID(it.ImdbID); err == nil {
				return mm, nil
			}
		}
	}
	return nil, fmt.Errorf("not found")
}

func gByGenre(g string, max int) []map[string]interface{} {
	res := map[string]map[string]interface{}{}
	seed := []string{"the", "a", "man", "love", "dark", "king", "matrix", "avengers"}
	for _, k := range seed {
		items := runS(k, 1)
		if items == nil {
			continue
		}
		for _, it := range items {
			if it.Type != "movie" || res[it.ImdbID] != nil {
				continue
			}
			md, err := byID(it.ImdbID)
			if err != nil {
				continue
			}
			if gg, ok := md["Genre"].(string); ok && strings.Contains(strings.ToLower(gg), strings.ToLower(g)) {
				res[it.ImdbID] = md
				if len(res) >= max {
					break
				}
			}
		}
		if len(res) >= max {
			break
		}
	}
	out := []map[string]interface{}{}
	for _, v := range res {
		out = append(out, v)
	}
	return out
}

func gByPerson(name, field string, max int) []map[string]interface{} {
	res := map[string]map[string]interface{}{}
	seed := []string{"the", "a", "man", "love"}
	for i, k := range seed {
		q := k
		if i%2 == 0 {
			q = name
		}
		items := runS(q, 1)
		if items == nil {
			continue
		}
		for _, it := range items {
			if it.Type != "movie" || res[it.ImdbID] != nil {
				continue
			}
			md, err := byID(it.ImdbID)
			if err != nil {
				continue
			}
			if v, ok := md[field].(string); ok && strings.Contains(strings.ToLower(v), strings.ToLower(name)) {
				res[it.ImdbID] = md
				if len(res) >= max {
					break
				}
			}
		}
		if len(res) >= max {
			break
		}
	}
	out := []map[string]interface{}{}
	for _, v := range res {
		out = append(out, v)
	}
	return out
}

func rVal(m map[string]interface{}) float64 {
	if r, ok := m["imdbRating"].(string); ok && r != "N/A" {
		if f, err := strconv.ParseFloat(r, 64); err == nil {
			return f
		}
	}
	return 0
}

func topN(list []map[string]interface{}, n int) []map[string]interface{} {
	sort.Slice(list, func(i, j int) bool { return rVal(list[i]) > rVal(list[j]) })
	if len(list) > n {
		return list[:n]
	}
	return list
}

func genreH(c *gin.Context) {
	g := c.Query("genre")
	if g == "" {
		c.JSON(400, gin.H{"error": "genre required"})
		return
	}
	all := gByGenre(g, 150)
	best := topN(all, 15)
	out := []gin.H{}
	for _, m := range best {
		out = append(out, gin.H{
			"Title":      m["Title"],
			"Year":       m["Year"],
			"imdbID":     m["imdbID"],
			"Genre":      m["Genre"],
			"imdbRating": m["imdbRating"],
		})
	}
	c.JSON(200, gin.H{"genre": g, "count": len(out), "movies": out})
}

func recH(c *gin.Context) {
	fav := c.Query("favorite_movie")
	if fav == "" {
		c.JSON(400, gin.H{"error": "favorite_movie required"})
		return
	}
	seed, err := byTitle(fav)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	limit := 20
	seen := map[string]bool{}
	if id, ok := seed["imdbID"].(string); ok && id != "" {
		seen[id] = true
	}
	recs := []map[string]interface{}{}
	if g, ok := seed["Genre"].(string); ok {
		for _, gg := range strings.Split(g, ",") {
			gg = strings.TrimSpace(gg)
			cands := topN(gByGenre(gg, limit), limit)
			for _, m := range cands {
				if id, ok := m["imdbID"].(string); ok && !seen[id] {
					seen[id] = true
					recs = append(recs, m)
					if len(recs) >= limit {
						break
					}
				}
			}
			if len(recs) >= limit {
				break
			}
		}
	}
	if len(recs) < limit {
		if d, ok := seed["Director"].(string); ok {
			for _, dir := range strings.Split(d, ",") {
				cands := topN(gByPerson(strings.TrimSpace(dir), "Director", limit), limit)
				for _, m := range cands {
					if id, ok := m["imdbID"].(string); ok && !seen[id] {
						seen[id] = true
						recs = append(recs, m)
						if len(recs) >= limit {
							break
						}
					}
				}
				if len(recs) >= limit {
					break
				}
			}
		}
	}
	if len(recs) < limit {
		if a, ok := seed["Actors"].(string); ok {
			for _, act := range strings.Split(a, ",") {
				cands := topN(gByPerson(strings.TrimSpace(act), "Actors", limit), limit)
				for _, m := range cands {
					if id, ok := m["imdbID"].(string); ok && !seen[id] {
						seen[id] = true
						recs = append(recs, m)
						if len(recs) >= limit {
							break
						}
					}
				}
				if len(recs) >= limit {
					break
				}
			}
		}
	}
	if len(recs) > limit {
		recs = recs[:limit]
	}
	out := []gin.H{}
	for _, m := range recs {
		out = append(out, gin.H{
			"Title":      m["Title"],
			"Year":       m["Year"],
			"imdbID":     m["imdbID"],
			"Genre":      m["Genre"],
			"Director":   m["Director"],
			"Actors":     m["Actors"],
			"imdbRating": m["imdbRating"],
		})
	}
	c.JSON(200, gin.H{"favorite_movie": seed["Title"], "recommendations": out})
}
