package importer

import (
	"bufio"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/NTRCodes/high-performance-file-processor/internal/config"
	"github.com/NTRCodes/high-performance-file-processor/internal/stamper"
	"github.com/sirupsen/logrus"
)

// ─── Demo SFTP client ────────────────────────────────────────────────────────

type demoSFTPClient struct {
	dataDir string
	logger  *logrus.Logger
}

func (c *demoSFTPClient) ListFiles() ([]os.FileInfo, error) {
	entries, err := os.ReadDir(c.dataDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read demo data directory: %w", err)
	}
	var files []os.FileInfo
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".csv") {
			info, err := e.Info()
			if err != nil {
				continue
			}
			files = append(files, info)
		}
	}
	c.logger.WithField("count", len(files)).Info("[DEMO] Listed files from local demo-data directory")
	return files, nil
}

func (c *demoSFTPClient) DownloadFile(remoteFile, localPath string) error {
	src := filepath.Join(c.dataDir, remoteFile)
	c.logger.WithFields(logrus.Fields{"source": src, "dest": localPath}).
		Info("[DEMO] Simulating SFTP download (copying from demo-data)")
	return demoFileCopy(src, localPath)
}

func (c *demoSFTPClient) RemoveFile(filename string) error {
	c.logger.WithField("file", filename).
		Info("[DEMO] Skipping SFTP delete so demo files persist for repeated runs")
	return nil
}

func (c *demoSFTPClient) Reconnect() error { return nil }
func (c *demoSFTPClient) Health() error    { return nil }
func (c *demoSFTPClient) Close() error     { return nil }

// ─── Demo S3 client ──────────────────────────────────────────────────────────

type demoS3Client struct {
	outputDir string
	logger    *logrus.Logger
}

func (c *demoS3Client) UploadFile(localPath, s3Key string) error {
	dest := filepath.Join(c.outputDir, "s3", s3Key)
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return fmt.Errorf("failed to create demo S3 dir: %w", err)
	}
	c.logger.WithFields(logrus.Fields{"s3Key": s3Key, "local_copy": dest}).
		Info("[DEMO] Simulating S3 upload (writing to demo-output/s3)")
	return demoFileCopy(localPath, dest)
}

func (c *demoS3Client) Health() error { return nil }

// ─── Demo database client ─────────────────────────────────────────────────────

type demoDBClient struct {
	logger      *logrus.Logger
	importCount int
	memberCount int
}

func (c *demoDBClient) ImportCopy(filePath string) error {
	lines, err := countLines(filePath)
	if err != nil {
		return fmt.Errorf("demo ImportCopy: %w", err)
	}
	c.logger.WithFields(logrus.Fields{"file": filepath.Base(filePath), "rows": lines, "table": "zzimport2"}).
		Info("[DEMO] Simulating PostgreSQL COPY operation (no real database)")
	time.Sleep(60 * time.Millisecond)
	c.importCount += lines
	return nil
}

func (c *demoDBClient) BatchImportUpsert(batchSize int) error {
	c.logger.WithFields(logrus.Fields{"batch_size": batchSize, "table": "zzmember_base"}).
		Info("[DEMO] Simulating optimised batch upsert (no real database)")
	time.Sleep(120 * time.Millisecond)
	c.memberCount += batchSize
	return nil
}

func (c *demoDBClient) GetImportStats() (map[string]interface{}, error) {
	return map[string]interface{}{
		"zzimport2_count":    c.importCount,
		"zzmember_base_count": c.memberCount,
		"latest_import_stamp": time.Now(),
		"demo_mode":           true,
	}, nil
}

func (c *demoDBClient) Health() error { return nil }
func (c *demoDBClient) Close() error  { return nil }

// ─── Demo metrics client ──────────────────────────────────────────────────────

type demoMetricsClient struct{ logger *logrus.Logger }

func (c *demoMetricsClient) SendBatchMetrics(batchID string, totalFiles, processedFiles int, startTime time.Time, success bool, errorMsg string) error {
	c.logger.WithFields(logrus.Fields{
		"batch_id": batchID, "total": totalFiles, "processed": processedFiles,
		"duration_sec": time.Since(startTime).Seconds(), "success": success,
	}).Info("[DEMO] Simulating batch metrics submission to Metrics API")
	return nil
}

func (c *demoMetricsClient) SendFileMetrics(batchJobID int, filename string, stageTimes map[string]float64, success bool, _ string) error {
	c.logger.WithFields(logrus.Fields{
		"batch_job_id": batchJobID, "file": filename, "stage_times": stageTimes, "success": success,
	}).Info("[DEMO] Simulating file metrics submission to Metrics API")
	return nil
}

func (c *demoMetricsClient) Health() error { return nil }



// ─── NewDemo constructor ──────────────────────────────────────────────────────

// NewDemo creates an Importer that runs entirely from local files — no SFTP,
// S3, database, or Metrics API credentials are required.
func NewDemo(cfg *config.Config) (*Importer, error) {
	logger := logrus.New()
	logger.SetLevel(logrus.InfoLevel)
	logger.SetFormatter(&logrus.TextFormatter{
		FullTimestamp:   true,
		TimestampFormat: "2006-01-02 15:04:05",
	})

	logger.Info("=========================================================")
	logger.Info("  DEMO MODE — no external services required              ")
	logger.Info("  Pipeline: demo-data -> stamper -> demo-output/s3       ")
	logger.Info("  Ctrl+C to stop                                         ")
	logger.Info("=========================================================")

	dirs := []string{
		cfg.DemoDataDir,
		filepath.Join(cfg.DemoOutputDir, "s3", "import"),
		cfg.OutfilesDir,
		cfg.TempDir,
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0755); err != nil {
			return nil, fmt.Errorf("failed to create directory %q: %w", d, err)
		}
	}

	if err := ensureDemoData(cfg.DemoDataDir, logger); err != nil {
		return nil, fmt.Errorf("failed to prepare demo data: %w", err)
	}

	logger.WithFields(logrus.Fields{
		"input":  cfg.DemoDataDir,
		"output": cfg.DemoOutputDir,
	}).Info("[DEMO] Directories ready")

	return &Importer{
		config:        cfg,
		logger:        logger,
		sftpClient:    &demoSFTPClient{dataDir: cfg.DemoDataDir, logger: logger},
		s3Client:      &demoS3Client{outputDir: cfg.DemoOutputDir, logger: logger},
		dbClient:      &demoDBClient{logger: logger},
		metricsClient: &demoMetricsClient{logger: logger},
		stamper:       stamper.New(logger),
	}, nil
}


// ─── Demo data generation ─────────────────────────────────────────────────────

// ensureDemoData creates synthetic CSV files in dataDir if none exist yet.
func ensureDemoData(dataDir string, logger *logrus.Logger) error {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".csv") {
			logger.WithField("dir", dataDir).Info("[DEMO] Existing demo data files found — skipping generation")
			return nil
		}
	}

	logger.Info("[DEMO] Generating synthetic demo CSV files...")
	batches := []struct {
		name string
		n    int
	}{
		{"members_20240115_103000.csv", 50},
		{"members_20240116_091500.csv", 75},
		{"members_20240117_140000.csv", 100},
	}
	for _, b := range batches {
		p := filepath.Join(dataDir, b.name)
		if err := generateDemoCSV(p, b.n); err != nil {
			return fmt.Errorf("failed to generate %s: %w", b.name, err)
		}
		logger.WithFields(logrus.Fields{"file": b.name, "records": b.n}).Info("[DEMO] Generated demo file")
	}
	return nil
}

// generateDemoCSV writes numRecords rows of realistic-looking member CSV data.
// The 44 columns match the zzimport2 table schema (stamp is appended by the stamper).
func generateDemoCSV(filePath string, numRecords int) error {
	f, err := os.Create(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	w := bufio.NewWriter(f)
	defer w.Flush()

	// Header row — skipped by insertBatch() because it contains "SSN"
	fmt.Fprintln(w, "SSN,UBCID,FirstName,MiddleName,LastName,Address1,Address2,City,State,Zip,Phone1,Phone2,Email,Local,PrevLocal,Dues,DOB,Ethnicity,PaidThru,Gender,Citizen,InitDate,InitDueAmt,InitPayAmt,IndDate,CreditBal,CurrBal,Supp,Clic,SkillAddRemove,SkillCode,SkillDate,Magazine,TaxSched,PayrollDed,EmpNum,PollDist,Delegate,Lang,Status,Class,Craft,Party,Veteran")

	firstNames := []string{"James", "Mary", "Robert", "Patricia", "John", "Jennifer", "Michael", "Linda", "David", "Barbara"}
	lastNames  := []string{"Smith", "Johnson", "Williams", "Brown", "Jones", "Garcia", "Miller", "Davis", "Wilson", "Taylor"}
	cities     := []string{"Seattle", "Portland", "Spokane", "Tacoma", "Bellevue", "Olympia", "Renton", "Kirkland", "Redmond", "Bothell"}
	crafts     := []string{"JW", "AP", "JM", "WE", "IC"}
	statuses   := []string{"A", "I", "R"}
	genders    := []string{"M", "F"}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	for i := 1; i <= numRecords; i++ {
		fn := firstNames[rng.Intn(len(firstNames))]
		ln := lastNames[rng.Intn(len(lastNames))]
		// 44 fields matching zzimport2 column order
		row := strings.Join([]string{
			fmt.Sprintf("%09d", rng.Intn(900000000)+100000000), // ssn
			fmt.Sprintf("U%06d", i+rng.Intn(999999)),           // ubcid
			fn, "", ln,                                          // first_name, middle_name, last_name
			fmt.Sprintf("%d Demo St", 100+rng.Intn(9900)),       // address_1
			"",                                                  // address_2
			cities[rng.Intn(len(cities))], "WA",                // city, state
			fmt.Sprintf("%05d", 98000+rng.Intn(999)),            // zip
			fmt.Sprintf("555-%04d", rng.Intn(9999)), "",         // phone1, phone2
			fmt.Sprintf("%s.%s%d@example.com", strings.ToLower(fn), strings.ToLower(ln), i), // email
			fmt.Sprintf("%d", 100+rng.Intn(900)), "",            // local, prev_local
			fmt.Sprintf("%.2f", 25.0+float64(rng.Intn(50))),    // dues
			fmt.Sprintf("%d%02d%02d", 1950+rng.Intn(50), 1+rng.Intn(12), 1+rng.Intn(28)), // dob
			"N",                                                 // ethnicity
			"20241231",                                          // paid_thru
			genders[rng.Intn(len(genders))], "Y",               // gender, citizen
			fmt.Sprintf("%d0601", 1990+rng.Intn(34)),            // init_date
			"25.00", "25.00",                                    // init_due_amt, init_pay_amt
			"", "", "",                                          // ind_date, credit_bal, curr_bal
			"", "",                                              // supp, clic
			"", "", "",                                          // skill_add_remove, skill_code, skill_date
			"Y", "", "",                                         // magazine, tax_sched, payroll_ded
			"", "", "",                                          // emp_num, poll_dist, delegate
			"EN",                                               // lang
			statuses[rng.Intn(len(statuses))], "A",             // status, class
			crafts[rng.Intn(len(crafts))],                       // craft
			"N", "N",                                            // party, veteran
		}, ",")
		fmt.Fprintln(w, row)
	}
	return nil
}

// ─── Shared helpers ───────────────────────────────────────────────────────────

// demoFileCopy copies src to dst.
func demoFileCopy(src, dst string) error {
	s, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer s.Close()
	d, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("create dest: %w", err)
	}
	defer d.Close()
	_, err = io.Copy(d, s)
	return err
}

// countLines counts non-empty lines in a file.
func countLines(filePath string) (int, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "" {
			n++
		}
	}
	return n, sc.Err()
}
