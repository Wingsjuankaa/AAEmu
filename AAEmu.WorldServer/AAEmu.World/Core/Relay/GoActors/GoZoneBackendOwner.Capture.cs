#nullable enable
using AAEmu.Game.Models.Game.Models;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoZoneBackendOwner
{
    private TaskCompletionSource<bool>? _worldPump;
    private int _worldPumpBudget;
    private GoZoneWorldCaptureSchedule? _captureSchedule;
    private GameStanceType? _autonomousStance;

    // The first caller selects the batch budget for this operation. Concurrent
    // callers share its Task; only a later, sequential call starts another pump.
    public Task PumpWorldAsync(int maxActors = 16)
    {
        if (maxActors is < 1 or > 10000) throw new ArgumentOutOfRangeException(nameof(maxActors));
        RequireCurrent();
        TaskCompletionSource<bool> completion;
        bool existing;
        lock (_gate)
        {
            if (_revoking || _closed) throw new InvalidOperationException("Backend owner revoked");
            if (_captureSchedule is { } schedule && maxActors > schedule.MaxActorsPerPump)
                throw new InvalidOperationException("Pump exceeds this capture registration's batch ceiling");
            existing = _worldPump != null;
            if (_worldPump is { } active) completion = active;
            else
            {
                completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
                _worldPump = completion;
                _worldPumpBudget = maxActors;
            }
        }
        KickDeferredQueue(); // Validated admission, and never under a World/owner gate.
        if (existing) return completion.Task;
        try
        {
            _ = Enqueue(async () =>
            {
                try
                {
                    await PumpWorldCoreAsync(maxActors).ConfigureAwait(false);
                    CompleteWorldPump(completion, null);
                }
                catch (Exception error)
                {
                    CompleteWorldPump(completion, error);
                    throw; // The existing FIFO fail-close path revokes the owner.
                }
            });
        }
        catch (Exception error) { CompleteWorldPump(completion, error); }
        return completion.Task;
    }
    private void CompleteWorldPump(TaskCompletionSource<bool> completion, Exception? error)
    {
        lock (_gate)
        {
            if (ReferenceEquals(_worldPump, completion)) { _worldPump = null; _worldPumpBudget = 0; }
            if (error == null) completion.TrySetResult(true);
            else { completion.TrySetException(error); _ = completion.Task.Exception; }
        }
    }

    public GoZoneWorldCaptureSchedule StartCaptureSchedule(GoZoneBackendTicket expected,
        GoZoneWorldCaptureOptions options, TimeProvider? timeProvider = null)
    {
        ArgumentNullException.ThrowIfNull(options);
        options.Validate(_reservation.Options.Capacity);
        RequireCurrent();
        GoZoneWorldCaptureSchedule schedule;
        lock (_gate)
        {
            if (expected != Ticket || _revoking || _closed || _captureSchedule != null ||
                (_worldPump != null && _worldPumpBudget > options.MaxActorsPerPump))
                throw new InvalidOperationException("Capture requires the current ticket, no registration and an in-flight pump within its ceiling");
            schedule = new(this, options, timeProvider ?? TimeProvider.System);
            _captureSchedule = schedule;
        }
        schedule.Start(); // No timer callback, dispatcher or await under the owner gate.
        return schedule;
    }
    private void StopCaptureSchedule()
    {
        GoZoneWorldCaptureSchedule? schedule; lock (_gate) schedule = _captureSchedule;
        schedule?.Stop();
    }
    private Task DrainCaptureScheduleAsync()
    { lock (_gate) return _captureSchedule?.DrainAsync() ?? Task.CompletedTask; }
    internal void ReleaseCaptureSchedule(GoZoneWorldCaptureSchedule expected)
    {
        lock (_gate)
            if (ReferenceEquals(_captureSchedule, expected)) _captureSchedule = null;
    }

    // One-way explicit policy for this assignment; a manual H5 owner never
    // enters this branch. It does not claim navigation or native AI admission.
    public void EnableAutonomousMovementPolicy(GoZoneBackendTicket expected, GameStanceType expectedStance)
    {
        if (expectedStance is not (GameStanceType.Combat or GameStanceType.Relaxed))
            throw new ArgumentOutOfRangeException(nameof(expectedStance));
        RequireCurrent();
        lock (_gate)
        {
            if (expected != Ticket || Ticket.ActorAssignment.Profile != GoActorProfile.WorldActionsV5 ||
                _revoking || _closed || _autonomousStance != null || _actionCompletion != null || _lastActionSequence != 0)
                throw new InvalidOperationException("Autonomous policy requires a fresh exact H5 owner");
            _autonomousStance = expectedStance;
        }
    }
    private bool AutonomousMovementAllowed(Npc npc, in GoZoneWorldMove move)
    {
        GameStanceType? stance; lock (_gate) stance = _autonomousStance;
        if (stance == null) return true; // Unchanged manual H5 policy.
        var value = GameNpcMovementEligibilityLab.Capture(npc,
            new(Ticket.Mapping.RuntimeWorldId, Ticket.Mapping.TransformInstanceId, Ticket.Mapping.SpatialZoneId));
        // Stops are also rejected under CC/controller ownership: rejection is
        // not an idle packet and cannot stop or steal the controller's motion.
        return value.KnownActorModel && value.KnownStance && value.GroundModel &&
            value.Stance == stance.Value && move.Stance == unchecked((sbyte)stance.Value) && !value.InBattle &&
            !value.Dead && !value.LifeUnavailable && !value.Stun && !value.Sleep && !value.Root &&
            !value.Knockdown && !value.Fastened && !value.Shackle && !value.Snare && !value.ControllerRunning &&
            float.IsFinite(value.BaseMoveSpeed) && value.BaseMoveSpeed > 0 &&
            BitConverter.SingleToInt32Bits(value.MoveSpeedMul) == 0x3f800000 &&
            float.IsFinite(value.EffectiveMoveSpeed) && value.EffectiveMoveSpeed > 0;
    }
}
