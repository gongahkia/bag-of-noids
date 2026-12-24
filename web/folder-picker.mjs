// Opens the computer's own "choose a folder" window. The starting folder is
// passed as an argument (or an environment value on Windows), never as code.
import { execFile } from 'node:child_process';

export function folderPickerCommand(platform, start) {
  const title = 'Choose a folder for Bag of Noids';
  if (platform === 'darwin') return ['osascript', ['-e', 'on run argv\nactivate\nset chosen to choose folder with prompt (item 1 of argv) default location (POSIX file (item 2 of argv))\nreturn POSIX path of chosen\nend run', '--', title, start]];
  if (platform === 'linux') return ['zenity', ['--file-selection', '--directory', '--title=' + title, '--filename=' + start.replace(/\/?$/, '/')]];
  if (platform === 'win32') return ['powershell.exe', ['-NoProfile', '-STA', '-Command', "Add-Type -AssemblyName System.Windows.Forms;$d=New-Object System.Windows.Forms.FolderBrowserDialog;$d.Description='" + title + "';$d.SelectedPath=$env:NOIDS_FOLDER;if($d.ShowDialog() -eq 'OK'){[Console]::OutputEncoding=[Text.Encoding]::UTF8;$d.SelectedPath}"]];
}

export function folderPicker({ platform = process.platform, run = execFile } = {}) {
  let open;
  return {
    // The chosen folder, or an empty path when the person cancels.
    choose(start) {
      if (open) throw new Error('The folder window is already open.');
      const command = folderPickerCommand(platform, start);
      if (!command) throw new Error('This computer has no folder window. Start Bag of Noids from the folder you want.');
      open = new Promise((resolve, reject) => run(command[0], command[1], { timeout: 10 * 60 * 1000, env: { ...process.env, NOIDS_FOLDER: start } }, (error, stdout) => {
        const path = String(stdout || '').replace(/\r?\n$/, '');
        if (!error) resolve({ path: path.length > 1 ? path.replace(/\/$/, '') : path });
        else if (error.code === 'ENOENT') reject(new Error('This computer has no folder window. Start Bag of Noids from the folder you want.'));
        else if (error.code === 1 && (platform !== 'darwin' || /-128/.test(error.message))) resolve({ path: '' }); // cancelled
        else reject(new Error('The folder window could not open. Try again.'));
      })).finally(() => { open = undefined; });
      return open;
    },
  };
}
