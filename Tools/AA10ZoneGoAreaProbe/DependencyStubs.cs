// The standalone probe needs no server startup or NuGet packages. Only logging
// and the exception wrapper are stubbed; readers and all area types are linked.
namespace NLog
{
    public sealed class Logger
    {
        public void Debug(string message) { }
    }

    public static class LogManager
    {
        public static Logger GetCurrentClassLogger() => new();
    }
}

namespace AAEmu.Commons.Exceptions
{
    public class GameException(string message) : Exception(message);
}
