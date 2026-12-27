// Opens the computer's own window to choose a folder or a file. The starting folder is
// passed as an argument (or an environment value on Windows), never as code.
import { execFile } from 'node:child_process';

export function folderPickerCommand(platform, start, file = false) {
  const title = file ? 'Choose a file for Bag of Noids' : 'Choose a folder for Bag of Noids';
  if (platform === 'darwin') return ['osascript', ['-e', 'on run argv\nactivate\nset chosen to choose ' + (file ? 'file' : 'folder') + ' with prompt (item 1 of argv) default location (POSIX file (item 2 of argv))\nreturn POSIX path of chosen\nend run', '--', title, start]];
  if (platform === 'linux') return ['zenity', ['--file-selection', ...file ? [] : ['--directory'], '--title=' + title, '--filename=' + start.replace(/\/?$/, '/')]];
  if (platform === 'win32' && file) return ['powershell.exe', ['-NoProfile', '-STA', '-Command', "Add-Type -AssemblyName System.Windows.Forms;$d=New-Object System.Windows.Forms.OpenFileDialog;$d.Title='" + title + "';$d.InitialDirectory=$env:NOIDS_FOLDER;if($d.ShowDialog() -eq 'OK'){[Console]::OutputEncoding=[Text.Encoding]::UTF8;$d.FileName}"]];
  if (platform === 'win32') return ['powershell.exe', ['-NoProfile', '-STA', '-Command', "Add-Type -AssemblyName System.Windows.Forms;$d=New-Object System.Windows.Forms.FolderBrowserDialog;$d.Description='" + title + "';$d.SelectedPath=$env:NOIDS_FOLDER;if($d.ShowDialog() -eq 'OK'){[Console]::OutputEncoding=[Text.Encoding]::UTF8;$d.SelectedPath}"]];
}

export function folderPicker({ platform = process.platform, run = execFile } = {}) {
  let open;
  const none = file => file ? 'This computer has no window for choosing files. Type the file’s location instead.' : 'This computer has no folder window. Start Bag of Noids from the folder you want.';
  return {
    // The chosen folder or file, or an empty path when the person cancels.
    choose(start, file = false) {
      if (open) throw new Error('A window for choosing is already open.');
      const command = folderPickerCommand(platform, start, file);
      if (!command) throw new Error(none(file));
      open = new Promise((resolve, reject) => run(command[0], command[1], { timeout: 10 * 60 * 1000, env: { ...process.env, NOIDS_FOLDER: start } }, (error, stdout) => {
        const path = String(stdout || '').replace(/\r?\n$/, '');
        if (!error) resolve({ path: path.length > 1 ? path.replace(/\/$/, '') : path });
        else if (error.code === 'ENOENT') reject(new Error(none(file)));
        else if (error.code === 1 && (platform !== 'darwin' || /-128/.test(error.message))) resolve({ path: '' }); // cancelled
        else reject(new Error('The window could not open. Try again.'));
      })).finally(() => { open = undefined; });
      return open;
    },
  };
}
