# Start/stop the Shipyard demo instance to save credits.
# A stopped instance costs only the disk and Elastic IP (about $7/month).
param(
    [Parameter(Mandatory)][ValidateSet('start', 'stop', 'status')][string]$Action,
    [string]$Region = 'us-east-1'
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location (Join-Path $root 'infra')
try { $id = (terraform output -raw instance_id).Trim() } finally { Pop-Location }

switch ($Action) {
    'start' {
        aws ec2 start-instances --region $Region --instance-ids $id --query 'StartingInstances[0].CurrentState.Name' --output text
        aws ec2 wait instance-running --region $Region --instance-ids $id
        Write-Host 'Running. Services take about a minute to come up: https://ship-yard.page'
    }
    'stop' {
        aws ec2 stop-instances --region $Region --instance-ids $id --query 'StoppingInstances[0].CurrentState.Name' --output text
    }
    'status' {
        aws ec2 describe-instances --region $Region --instance-ids $id --query 'Reservations[0].Instances[0].{state:State.Name,type:InstanceType,ip:PublicIpAddress}' --output table
    }
}
