package workspace_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/kuttiproject/workspace"
)

const tsubdirname = "testsubdir"

func TestSet(t *testing.T) {
	defer workspace.Reset()

	// Set workspace, check kutti-config and kutti-reset subdirectories
	tdir := t.TempDir()
	wdir := filepath.Join(tdir, "wksp1")
	confdir := filepath.Join(wdir, "kutti-config")
	cachedir := filepath.Join(wdir, "kutti-cache")
	cachesubdir := filepath.Join(cachedir, tsubdirname)

	t.Logf("Setting workspace to %v", wdir)
	workspace.Set(wdir)

	err := checkdir(wdir)
	if err != nil {
		t.Errorf(
			"Setting workdir to %v failed: %v",
			wdir,
			err,
		)
	}

	checkdirfunc(t, confdir, "Configdir", workspace.ConfigDir)

	checkdirfunc(t, cachedir, "Cachedir", workspace.CacheDir)

	checkdirfunc(t, cachesubdir, "Cachesubdir", func() (string, error) {
		return workspace.CacheSubDir(tsubdirname)
	})
}

func TestReset(t *testing.T) {
	// Reset workspace, check UserConfigDir/kutti and UserCacheDir/kutti
	t.Logf("Resetting workspace")
	workspace.Reset()

	confdir, _ := os.UserConfigDir()
	confdir = filepath.Join(confdir, "kutti")
	cachedir, _ := os.UserCacheDir()
	cachedir = filepath.Join(cachedir, "kutti")
	cachesubdir := filepath.Join(cachedir, tsubdirname)

	checkdirfunc(t, confdir, "Post-reset Configdir", workspace.ConfigDir)

	checkdirfunc(t, cachedir, "Post-reset Cachedir", workspace.CacheDir)

	checkdirfunc(t, cachesubdir, "Post-reset Cachesubdir", func() (string, error) {
		return workspace.CacheSubDir(tsubdirname)
	})

	os.RemoveAll(cachesubdir)
}

func TestSetWithPopulatedDirectory(t *testing.T) {
	defer workspace.Reset()

	// Set workspace to prepopulated directory, and check failure
	tdir := t.TempDir()
	wdir := filepath.Join(tdir, "wksp1")
	confdir := filepath.Join(wdir, "kutti-config")
	cachedir := filepath.Join(wdir, "kutti-cache")

	// Set workspace to populated directory
	t.Logf("Setting workspace to %v", wdir)
	workspace.Set(wdir)

	checkpopulateddirfunc(t, confdir, "Configdir", workspace.ConfigDir)

	checkpopulateddirfunc(t, cachedir, "Cachedir", workspace.CacheDir)

	_, err := workspace.ConfigDir()
	if err != nil {
		t.Errorf("Post-cleanup Configdir failed with: %v", err)
	}

	_, err = workspace.CacheDir()
	if err != nil {
		t.Errorf("Post-cleanup Cachedir failed with: %v", err)
	}

	cachesubdir := filepath.Join(cachedir, tsubdirname)

	checkpopulateddirfunc(t, cachesubdir, "Cachesubdir", func() (string, error) {
		return workspace.CacheSubDir(tsubdirname)
	})
}

// A new account may not have the directories that the user's config and
// cache locations are in, like ~/.config and ~/.cache on Linux. The default
// config and cache directories must be created with their parents.
func TestResetWithMissingParents(t *testing.T) {
	defer workspace.Reset()

	// Point every variable that os.UserConfigDir and os.UserCacheDir use,
	// on any platform, at places that do not exist.
	home := filepath.Join(t.TempDir(), "newuser")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("USERPROFILE", home)
	t.Setenv("AppData", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LocalAppData", filepath.Join(home, "AppData", "Local"))

	workspace.Reset()

	confdir, err := workspace.ConfigDir()
	if err != nil {
		t.Fatalf("ConfigDir failed with: %v", err)
	}
	if !isdir(confdir) {
		t.Errorf("ConfigDir returned %v, which is not a directory", confdir)
	}

	cachedir, err := workspace.CacheDir()
	if err != nil {
		t.Fatalf("CacheDir failed with: %v", err)
	}
	if !isdir(cachedir) {
		t.Errorf("CacheDir returned %v, which is not a directory", cachedir)
	}

	cachesubdir, err := workspace.CacheSubDir(filepath.Join("images", "deeper"))
	if err != nil {
		t.Fatalf("CacheSubDir failed with: %v", err)
	}
	if !isdir(cachesubdir) {
		t.Errorf("CacheSubDir returned %v, which is not a directory", cachesubdir)
	}
}

// The same for a workspace path whose parents do not exist.
func TestSetWithMissingParents(t *testing.T) {
	defer workspace.Reset()

	wdir := filepath.Join(t.TempDir(), "missing", "parents", "wksp1")

	err := workspace.Set(wdir)
	if err != nil {
		t.Fatalf("Setting workspace to %v failed with: %v", wdir, err)
	}

	confdir, err := workspace.ConfigDir()
	if err != nil {
		t.Fatalf("ConfigDir failed with: %v", err)
	}
	if want := filepath.Join(wdir, "kutti-config"); confdir != want || !isdir(confdir) {
		t.Errorf("ConfigDir returned %v, want existing directory %v", confdir, want)
	}
}

// A path that has a file where a directory should be is still an error, and
// is not changed or replaced.
func TestSetThroughAFile(t *testing.T) {
	defer workspace.Reset()

	tdir := t.TempDir()
	filepath1 := filepath.Join(tdir, "afile")
	if err := os.WriteFile(filepath1, []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := workspace.Set(filepath1); err == nil {
		t.Error("Setting the workspace to a file should have failed")
	}

	if err := workspace.Set(filepath.Join(filepath1, "below")); err == nil {
		t.Error("Setting the workspace to a path below a file should have failed")
	}

	content, err := os.ReadFile(filepath1)
	if err != nil || string(content) != "content" {
		t.Errorf("the file was changed: %q, %v", content, err)
	}
}

func isdir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func TestWithNoPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions are not enforced on Windows")
	}

	if os.Geteuid() == 0 {
		t.Skip("root is not stopped by directory permissions")
	}

	defer workspace.Reset()

	tdir := t.TempDir()
	wpath := filepath.Join(tdir, "wksp1")
	err := os.Mkdir(wpath, 0)
	if err != nil {
		t.Logf(
			"Workspace directory creation failed with: %v",
			err,
		)
		t.FailNow()
	}

	err = workspace.Set(wpath)
	if err != nil {
		t.Logf("Error on trying to set workspace: %v", err)
		t.Fail()
	}

	_, err = workspace.ConfigDir()
	if err == nil {
		t.Logf("There should have been an error getting config directory.")
		t.Fail()
	}

	_, err = workspace.CacheDir()
	if err == nil {
		t.Logf("There should have been an error getting cache directory.")
		t.Fail()
	}

	_, err = workspace.CacheSubDir(tsubdirname)
	if err == nil {
		t.Logf("There should have been an error getting cache subdirectory.")
		t.Fail()
	}

	wpath = filepath.Join(wpath, "subwksp")
	err = workspace.Set(wpath)
	if err == nil {
		t.Logf("There should have been an error setting workspace directory.")
		t.Fail()
	}
}

func checkdir(dirpath string) error {
	dirinfo, err := os.Stat(dirpath)
	if err == nil && !dirinfo.IsDir() {
		err = errors.New("not a directory")
	}
	return err
}

func checkdirfunc(t *testing.T, expectedresult string, funcname string, f func() (string, error)) {
	funcresult, funcerr := f()
	if funcresult != expectedresult ||
		funcerr != nil {

		t.Errorf(
			"%v failed. Expected %v, got %v with error %v",
			funcname,
			expectedresult,
			funcresult,
			funcerr,
		)
	}
}

func checkpopulateddirfunc(t *testing.T, dirpath string, funcname string, f func() (string, error)) {
	// Set up files instead of directories
	dirblockfile, err := os.Create(dirpath)
	if err != nil {
		t.Errorf("Could not create temporary file %v: %v", dirpath, err)
	}
	dirblockfile.Close()

	_, err = f()
	if err == nil {
		t.Errorf("%v in populated directory should have failed.", funcname)
	}

	// Clean up files
	os.Remove(dirpath)
}

// File config manager tests
type sampledata struct {
	Name string
	Age  int
}

func (sd *sampledata) Serialize() ([]byte, error) {
	return json.Marshal(sd)
}

func (sd *sampledata) Deserialize(data []byte) error {
	var loadedconfig sampledata
	err := json.Unmarshal(data, &loadedconfig)
	if err == nil {
		sd.Name = loadedconfig.Name
		sd.Age = loadedconfig.Age
	}
	return err
}

func (sd *sampledata) SetDefaults() {
	*sd = sampledata{
		Name: "Test",
		Age:  42,
	}
}

func TestFileConfigManager(t *testing.T) {
	// Uncomment to see detailed logs
	// kuttilog.Setloglevel(kuttilog.Debug)

	tdir := t.TempDir()
	workspace.Set(tdir)
	defer workspace.Reset()

	config := &sampledata{}

	// Test NewFileConfigManager
	// Should not accept empty filename
	_, err := workspace.NewFileConfigManager("", config)
	if err == nil {
		t.Logf("NewFileConfigmanager should not have accepted an empty filename")
		t.FailNow()
	}

	// Should not accept a filename with path
	fpath := filepath.Join(os.TempDir(), "testfile.json")
	_, err = workspace.NewFileConfigManager(fpath, config)
	if err == nil {
		t.Logf("NewFileConfigmanager should not have accepted a filename with a path")
		t.FailNow()
	}

	fpath = "testfile.json"
	fcm, err := workspace.NewFileConfigManager(fpath, config)
	if err != nil {
		t.Logf("Error while getting new ConfigManager: %v", err)
		t.FailNow()
	}

	err = fcm.Load()
	if err != nil {
		t.Logf("Error while loading new ConfigManager: %v", err)
		t.FailNow()
	}

	if config.Name != "Test" || config.Age != 42 {
		t.Logf("ConfigManager.Load() failed to set default values. Values are: %#v", config)
		t.Fail()
	}

	config.Name = "Test2"
	config.Age = 47

	err = fcm.Save()
	if err != nil {
		t.Logf("ConfigManager.Save() failed with: %v", err)
		t.FailNow()
	}

	// Test Load()
	fcm.Reset()

	err = fcm.Load()
	if err != nil {
		t.Logf("Error while loading ConfigManager: %v", err)
		t.FailNow()
	}

	if config.Name != "Test2" || config.Age != 47 {
		t.Logf("ConfigManager.Load() failed to retrieve values. Values are: %#v", config)
		t.Fail()
	}

	// Test Load failure
	fcm.Reset()

	// Replace the workspace directory with a file, so that the config
	// directory cannot be had. Removing the directory would not do:
	// it is created again, with any missing parents.
	err = os.RemoveAll(tdir)
	if err != nil {
		t.Logf("Removing directory returned error: %v", err)
		t.FailNow()
	}

	err = os.WriteFile(tdir, []byte("not a directory"), 0o644)
	if err != nil {
		t.Logf("Replacing directory with a file returned error: %v", err)
		t.FailNow()
	}

	err = fcm.Load()
	if err == nil {
		t.Log("Load should have caused an error.")
		t.Fail()
	}

}

// Test file utilities
func TestChecksum(t *testing.T) {
	result, err := workspace.ChecksumFile("workspace_test.go")
	if err != nil {
		t.Logf("Checksum failed with error:%v", err)
		t.FailNow()
	}
	t.Logf("Checksum is '%v'", result)
}

func TestCopyFile(t *testing.T) {
	sourceresult, err := workspace.ChecksumFile("workspace_test.go")
	if err != nil {
		t.Logf("Checksum source failed with error:%v", err)
		t.FailNow()
	}
	t.Logf("Source Checksum is '%v'", sourceresult)

	err = workspace.CopyFile("workspace_test.go", "deletethis_test.xxx", 1000, true)
	if err != nil {
		t.Logf("Copyfile failed with error:%v", err)
		t.FailNow()
	}

	defer os.Remove("deletethis_test.xxx")

	destresult, err := workspace.ChecksumFile("deletethis_test.xxx")
	if err != nil {
		t.Logf("Checksum of destination failed with error:%v", err)
		t.FailNow()
	}
	t.Logf("Destination Checksum is '%v'", destresult)

	if destresult != sourceresult {
		t.Log("Source and destination checksums don't match. Copy was faulty.")
		t.FailNow()
	}

	// Try failing the copy due to destination being present
	err = workspace.CopyFile("workspace_test.go", "deletethis_test.xxx", 1000, false)
	if err == nil {
		t.Log("Copying without overwrite should have caused an error.")
		t.Fail()
	}

}

func TestCopyFileWithProgress(t *testing.T) {
	sourceresult, err := workspace.ChecksumFile("workspace_test.go")
	if err != nil {
		t.Logf("Checksum source failed with error:%v", err)
		t.FailNow()
	}
	t.Logf("Source Checksum is '%v'", sourceresult)

	pfuncCalled := false
	pfuncCallCount := 0
	pfunc := func(current int64, total int64) {
		pfuncCalled = true
		pfuncCallCount += 1
		t.Logf("   copied %v bytes/%v bytes.", current, total)
	}

	err = workspace.CopyFileWithProgress("workspace_test.go", "deletethis_test.xxx", 1000, true, pfunc)
	if err != nil {
		t.Logf("CopyfileWithProgress failed with error:%v", err)
		t.FailNow()
	}

	defer os.Remove("deletethis_test.xxx")

	destresult, err := workspace.ChecksumFile("deletethis_test.xxx")
	if err != nil {
		t.Logf("Checksum of destination failed with error:%v", err)
		t.FailNow()
	}
	t.Logf("Destination Checksum is '%v'", destresult)

	if destresult != sourceresult {
		t.Log("Source and destination checksums don't match. Copy was faulty.")
		t.FailNow()
	}

	if !pfuncCalled {
		t.Log("Progress function was not called.")
		t.FailNow()
	}

	t.Logf("Progress func called %v times", pfuncCallCount)

	// Try failing the copy due to destination being present
	err = workspace.CopyFileWithProgress("workspace_test.go", "deletethis_test.xxx", 1000, false, pfunc)
	if err == nil {
		t.Log("Copying without overwrite should have caused an error.")
		t.Fail()
	}
}

func TestDownloadFileWithProgress(t *testing.T) {
	const dfilename = "soedit-1.0.tar.gz"

	pfuncCalled := false
	pfuncCallCount := 0
	pfunc := func(current int64, total int64) {
		pfuncCalled = true
		pfuncCallCount += 1
		t.Logf("   copied %v bytes/%v bytes.", current, total)
	}

	err := workspace.DownloadFileWithProgress(
		"https://github.com/rajch/soedit/releases/download/v1.0/soedit-1.0.tar.gz",
		dfilename,
		pfunc,
	)

	if err != nil {
		t.Logf("Downloadfile failed with error:%v\n", err)
		t.FailNow()
	}

	defer workspace.RemoveFile(dfilename)

	if !pfuncCalled {
		t.Log("Progress callback not invoked.")
		t.FailNow()
	}

	destresult, err := workspace.ChecksumFile(dfilename)
	if err != nil {
		t.Logf("Checksum of destination failed with error:%v", err)
		t.FailNow()
	}
	t.Logf("Destination Checksum is '%v'", destresult)

	if destresult != "1f7960f2a6629b7af53c2cd1e1a505691573f2ba52641f23ca8cbf4814aa3526" {
		t.Log("Checksum doesn't match. Download was faulty.")
		t.FailNow()
	}

	// Try downloading a non-existent file
	pfuncCalled = false
	pfuncCallCount = 0
	err = workspace.DownloadFileWithProgress(
		"https://github.com/rajch/soedit/releases/download/v1.0/soedit-1.0.tar.gz-notthere",
		dfilename,
		pfunc,
	)
	if err == nil {
		t.Log("Trying to download a non-existent file should have returned an error.")
		t.FailNow()
	}

	t.Logf("Download attempt returned error: %v", err)

	// Download file again to check overwriting
	pfuncCalled = false
	pfuncCallCount = 0
	err = workspace.DownloadFileWithProgress(
		"https://github.com/rajch/soedit/releases/download/v1.0/soedit-1.0.tar.gz",
		dfilename,
		pfunc,
	)
	if err != nil {
		t.Logf("Second download failed with error: %v", err)
		t.FailNow()
	}
}

func TestDownloadFile(t *testing.T) {
	const dfilename = "soedit-1.0.tar.gz"
	err := workspace.DownloadFile(
		"https://github.com/rajch/soedit/releases/download/v1.0/soedit-1.0.tar.gz",
		dfilename,
	)
	if err != nil {
		t.Logf("Downloadfile failed with error:%v\n", err)
		t.FailNow()
	}

	defer workspace.RemoveFile(dfilename)

	destresult, err := workspace.ChecksumFile(dfilename)
	if err != nil {
		t.Logf("Checksum of destination failed with error:%v", err)
		t.FailNow()
	}
	t.Logf("Destination Checksum is '%v'", destresult)

	if destresult != "1f7960f2a6629b7af53c2cd1e1a505691573f2ba52641f23ca8cbf4814aa3526" {
		t.Log("Checksum doesn't match. Download was faulty.")
		t.FailNow()
	}

	// Try downloading a non-existent file
	err = workspace.DownloadFile(
		"https://github.com/rajch/soedit/releases/download/v1.0/soedit-1.0.tar.gz-notthere",
		dfilename,
	)
	if err == nil {
		t.Log("Trying to download a non-existent file should have returned an error.")
		t.FailNow()
	}

	t.Logf("Download attempt returned error: %v", err)

	// Download file again to check overwriting
	err = workspace.DownloadFile(
		"https://github.com/rajch/soedit/releases/download/v1.0/soedit-1.0.tar.gz",
		dfilename,
	)
	if err != nil {
		t.Logf("Second download failed with error: %v", err)
		t.Fail()
	}
}

func TestRunWithResults(t *testing.T) {
	// Uncomment to see detailed logs
	// kuttilog.Setloglevel(kuttilog.Debug)

	t.Log("Testing runwithresults with 'hostname'...")
	output, err := workspace.RunWithResults("hostname")
	if err != nil {
		t.Logf("Exec failed with error:%v\n", err)
		t.Fail()
	}
	t.Logf("Output was: \n'%v'\n", output)

	t.Log("Testing runwithresults with 'go version'...")
	output, err = workspace.RunWithResults("go", "version")
	if err != nil {
		t.Logf("Exec failed with error:%v\n", err)
		t.Fail()
	}
	t.Logf("Output was: \n'%v'\n", output)
}
