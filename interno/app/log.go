package app

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Log struct {
	pasta string
	db    *sql.DB
	fuso  *time.Location
	mu    sync.Mutex
}

func (l *Log) Registrar(nivel, codigo, onde, detalhe string) {
	limpo := strings.NewReplacer("\r", " ", "\n", " / ", "\t", " ").Replace
	onde, detalhe = cortar(limpo(onde), 200), cortar(limpo(detalhe), 3000)
	agora := time.Now().In(l.fuso)
	linha := fmt.Sprintf("%s | %-5s | %s | %s | %s\n", agora.Format("02/01/2006 15:04:05"), nivel, codigo, onde, detalhe)

	l.mu.Lock()
	err := os.MkdirAll(l.pasta, 0o750)
	if err == nil {
		var f *os.File
		f, err = os.OpenFile(filepath.Join(l.pasta, agora.Format("2006-01-02")+".log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o640)
		if err == nil {
			_, err = f.WriteString(linha)
			f.Close()
		}
	}
	l.mu.Unlock()
	if err != nil {
		fmt.Fprintln(os.Stderr, "não consegui gravar na pasta log:", err)
	}
	if nivel == "ERRO" {
		fmt.Fprint(os.Stderr, linha)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := l.db.ExecContext(ctx, `INSERT INTO erros (nivel, codigo, onde, detalhe) VALUES ($1, $2, $3, $4)`, nivel, codigo, onde, strings.ToValidUTF8(detalhe, "?")); err != nil {
		fmt.Fprintln(os.Stderr, "não consegui copiar o erro para o banco:", err)
	}
}

func cortar(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
